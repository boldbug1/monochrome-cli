package sessionbridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// DefaultAddr is the loopback address the companion browser extension posts to.
const DefaultAddr = "127.0.0.1:47832"

const maxBodyBytes = 4096

// SessionUpdate holds a playback session received from the companion extension.
type SessionUpdate struct {
	Session string `json:"session"`
	Expires int64  `json:"expires"`
}

// StatusProvider returns the current session expiry for /health.
type StatusProvider func() (hasSession bool, expires int64)

// Server listens strictly on loopback so the user's browser extension can hand
// off a legitimate monochrome.st playback session without DevTools or copy-paste.
type Server struct {
	addr     string
	listener net.Listener
	httpSrv  *http.Server
	onUpdate func(SessionUpdate)
	statusFn StatusProvider

	mu      sync.RWMutex
	running bool
	lastErr string
}

// New creates a session bridge server bound to addr (defaults to DefaultAddr).
func New(addr string, onUpdate func(SessionUpdate), statusFn StatusProvider) *Server {
	if addr == "" {
		addr = DefaultAddr
	}
	return &Server{
		addr:     addr,
		onUpdate: onUpdate,
		statusFn: statusFn,
	}
}

// Start begins listening on the loopback address in the background.
// Calling Start on an already-used port records the error without failing app startup.
func (s *Server) Start() error {
	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		s.mu.Lock()
		s.running = false
		s.lastErr = err.Error()
		s.mu.Unlock()
		return fmt.Errorf("session bridge listen %s: %w", s.addr, err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/session", s.handleSession)

	srv := &http.Server{
		Handler:           s.withGuards(mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      5 * time.Second,
	}

	s.mu.Lock()
	s.addr = ln.Addr().String()
	s.listener = ln
	s.httpSrv = srv
	s.running = true
	s.lastErr = ""
	s.mu.Unlock()

	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.mu.Lock()
			s.running = false
			s.lastErr = err.Error()
			s.mu.Unlock()
		}
	}()
	return nil
}

// Addr returns the bound loopback address.
func (s *Server) Addr() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.addr
}

// State reports whether the bridge is actively listening and any startup error.
func (s *Server) State() (running bool, addr string, lastErr string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.running, s.addr, s.lastErr
}

// Close gracefully shuts down the loopback server.
func (s *Server) Close() error {
	s.mu.Lock()
	srv := s.httpSrv
	s.running = false
	s.httpSrv = nil
	s.mu.Unlock()
	if srv == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return srv.Shutdown(ctx)
}

func (s *Server) withGuards(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Guard against DNS rebinding: only accept loopback Host headers.
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if host != "127.0.0.1" && host != "localhost" {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}

		// Only accept requests from browser extensions (or non-browser local clients
		// without an Origin header). Random web pages are rejected to prevent CSRF.
		origin := r.Header.Get("Origin")
		if origin != "" && !isAllowedExtensionOrigin(origin) {
			http.Error(w, "forbidden origin", http.StatusForbidden)
			return
		}

		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Cache-Control", "no-store")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isAllowedExtensionOrigin(origin string) bool {
	o := strings.ToLower(strings.TrimSpace(origin))
	return strings.HasPrefix(o, "chrome-extension://") ||
		strings.HasPrefix(o, "moz-extension://") ||
		strings.HasPrefix(o, "extension://")
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var hasSession bool
	var expires int64
	if s.statusFn != nil {
		hasSession, expires = s.statusFn()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"app":         "monochrome-cli",
		"has_session": hasSession,
		"expires":     expires,
	})
}

func (s *Server) handleSession(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes))
	if err != nil {
		http.Error(w, "failed to read body", http.StatusBadRequest)
		return
	}
	var upd SessionUpdate
	if err := json.Unmarshal(body, &upd); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	upd.Session = strings.TrimSpace(upd.Session)
	if upd.Session == "" {
		http.Error(w, "missing session token", http.StatusBadRequest)
		return
	}
	if s.onUpdate != nil {
		s.onUpdate(upd)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"expires": upd.Expires,
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
