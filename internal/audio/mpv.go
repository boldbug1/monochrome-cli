package audio

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"
)

// MPVEvents delivers asynchronous playback events from mpv.
type MPVEvents struct {
	OnPosition func(sec float64)
	OnDuration func(sec float64)
	OnPause    func(paused bool)
	OnVolume   func(vol int)
	OnMute     func(muted bool)
	OnEOF      func()
}

// MPV manages an mpv subprocess controlled over JSON IPC.
type MPV struct {
	mu       sync.Mutex
	cmd      *exec.Cmd
	conn     net.Conn
	endpoint string
	reqID    atomic.Int64
	pending  map[int64]chan ipcResponse
	pendMu   sync.Mutex
	events   MPVEvents
	closed   atomic.Bool
}

type ipcRequest struct {
	Command   []any `json:"command"`
	RequestID int64 `json:"request_id"`
}

type ipcResponse struct {
	RequestID int64  `json:"request_id"`
	Error     string `json:"error"`
	Data      any    `json:"data"`
}

type ipcMessage struct {
	RequestID int64  `json:"request_id"`
	Event     string `json:"event"`
	Reason    string `json:"reason"`
	Name      string `json:"name"`
	Error     string `json:"error"`
	Data      any    `json:"data"`
}

// NewMPV starts an idle mpv subprocess and connects its JSON IPC pipe/socket.
func NewMPV(events MPVEvents) (*MPV, error) {
	mpvPath, err := exec.LookPath("mpv")
	if err != nil {
		return nil, errors.New("mpv not found on PATH; please install mpv")
	}

	endpoint := ipcEndpoint(os.Getpid())
	args := []string{
		"--no-video",
		"--idle=yes",
		"--no-terminal",
		"--really-quiet",
		"--input-ipc-server=" + endpoint,
		"--audio-display=no",
		"--cache=yes",
		"--demuxer-max-bytes=32MiB",
	}

	cmd := exec.Command(mpvPath, args...)
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start mpv: %w", err)
	}

	var conn net.Conn
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		c, derr := dialIPC(endpoint)
		if derr == nil {
			conn = c
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if conn == nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, errors.New("timed out connecting to mpv IPC endpoint")
	}

	m := &MPV{
		cmd:      cmd,
		conn:     conn,
		endpoint: endpoint,
		pending:  make(map[int64]chan ipcResponse),
		events:   events,
	}

	go m.readLoop()

	// Observe key playback properties.
	for id, prop := range []string{"time-pos", "duration", "pause", "volume", "mute"} {
		_, _ = m.command("observe_property", id+1, prop)
	}

	return m, nil
}

func (m *MPV) readLoop() {
	scanner := bufio.NewScanner(m.conn)
	scanner.Buffer(make([]byte, 0, 16*1024), 1024*1024)
	for scanner.Scan() {
		if m.closed.Load() {
			return
		}
		var msg ipcMessage
		if err := json.Unmarshal(scanner.Bytes(), &msg); err != nil {
			continue
		}
		if msg.RequestID != 0 && msg.Event == "" {
			m.pendMu.Lock()
			ch, ok := m.pending[msg.RequestID]
			if ok {
				delete(m.pending, msg.RequestID)
			}
			m.pendMu.Unlock()
			if ok {
				ch <- ipcResponse{
					RequestID: msg.RequestID,
					Error:     msg.Error,
					Data:      msg.Data,
				}
			}
			continue
		}
		m.handleEvent(msg)
	}
}

func (m *MPV) handleEvent(msg ipcMessage) {
	switch msg.Event {
	case "property-change":
		switch msg.Name {
		case "time-pos":
			if f, ok := asFloat(msg.Data); ok && m.events.OnPosition != nil {
				m.events.OnPosition(f)
			}
		case "duration":
			if f, ok := asFloat(msg.Data); ok && m.events.OnDuration != nil {
				m.events.OnDuration(f)
			}
		case "pause":
			if b, ok := msg.Data.(bool); ok && m.events.OnPause != nil {
				m.events.OnPause(b)
			}
		case "volume":
			if f, ok := asFloat(msg.Data); ok && m.events.OnVolume != nil {
				m.events.OnVolume(int(f + 0.5))
			}
		case "mute":
			if b, ok := msg.Data.(bool); ok && m.events.OnMute != nil {
				m.events.OnMute(b)
			}
		}
	case "end-file":
		if msg.Reason == "eof" && m.events.OnEOF != nil {
			m.events.OnEOF()
		}
	}
}

func (m *MPV) command(args ...any) (ipcResponse, error) {
	if m.closed.Load() {
		return ipcResponse{}, errors.New("mpv is closed")
	}
	id := m.reqID.Add(1)
	ch := make(chan ipcResponse, 1)

	m.pendMu.Lock()
	m.pending[id] = ch
	m.pendMu.Unlock()

	payload, err := json.Marshal(ipcRequest{Command: args, RequestID: id})
	if err != nil {
		m.pendMu.Lock()
		delete(m.pending, id)
		m.pendMu.Unlock()
		return ipcResponse{}, err
	}
	payload = append(payload, '\n')

	m.mu.Lock()
	_, werr := m.conn.Write(payload)
	m.mu.Unlock()
	if werr != nil {
		m.pendMu.Lock()
		delete(m.pending, id)
		m.pendMu.Unlock()
		return ipcResponse{}, werr
	}

	select {
	case resp := <-ch:
		if resp.Error != "" && resp.Error != "success" {
			return resp, fmt.Errorf("mpv command %v: %s", args[0], resp.Error)
		}
		return resp, nil
	case <-time.After(3 * time.Second):
		m.pendMu.Lock()
		delete(m.pending, id)
		m.pendMu.Unlock()
		return ipcResponse{}, fmt.Errorf("mpv command %v timed out", args[0])
	}
}

// Load opens and starts playing a URL or local manifest path.
func (m *MPV) Load(target string) error {
	_, err := m.command("loadfile", target, "replace")
	if err != nil {
		return err
	}
	_, _ = m.command("set_property", "pause", false)
	return nil
}

// SetPause sets explicit pause state.
func (m *MPV) SetPause(paused bool) error {
	_, err := m.command("set_property", "pause", paused)
	return err
}

// TogglePause flips play/pause state.
func (m *MPV) TogglePause() error {
	_, err := m.command("cycle", "pause")
	return err
}

// SeekRelative seeks forward or backward by seconds.
func (m *MPV) SeekRelative(sec float64) error {
	_, err := m.command("seek", sec, "relative")
	return err
}

// SeekAbsolute seeks to an absolute position in seconds.
func (m *MPV) SeekAbsolute(sec float64) error {
	if sec < 0 {
		sec = 0
	}
	_, err := m.command("seek", sec, "absolute")
	return err
}

// SetVolume sets mpv volume percentage (0-130, clamped to 0-100 here).
func (m *MPV) SetVolume(pct int) error {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	_, err := m.command("set_property", "volume", pct)
	return err
}

// ToggleMute toggles audio mute.
func (m *MPV) ToggleMute() error {
	_, err := m.command("cycle", "mute")
	return err
}

// Stop stops playback without exiting mpv.
func (m *MPV) Stop() error {
	_, err := m.command("stop")
	return err
}

// Close gracefully terminates the mpv subprocess and IPC connection.
func (m *MPV) Close() error {
	if !m.closed.CompareAndSwap(false, true) {
		return nil
	}
	m.mu.Lock()
	if m.conn != nil {
		_, _ = m.conn.Write([]byte(`{"command":["quit"]}` + "\n"))
		_ = m.conn.Close()
	}
	m.mu.Unlock()

	if m.cmd != nil && m.cmd.Process != nil {
		done := make(chan struct{})
		go func() {
			_ = m.cmd.Wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(1 * time.Second):
			_ = m.cmd.Process.Kill()
			<-done
		}
	}
	return nil
}

func asFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}
