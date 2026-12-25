package audio

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"math/cmplx"
	"os/exec"
	"sync"
	"time"
)

const (
	fftSize    = 1024
	sampleRate = 22050
	minFreqHz  = 60.0
	maxFreqHz  = 10000.0
)

// Analyzer taps audio from ffmpeg as mono 16-bit PCM and computes real-time
// FFT spectrum bars, falling peaks, and waveform samples.
type Analyzer struct {
	mu sync.Mutex

	enabled bool
	cancel  context.CancelFunc
	cmd     *exec.Cmd

	url      string
	active   bool
	paused   bool
	posSec   float64
	lastSync time.Time

	window   [fftSize]float64
	ring     [fftSize]float64
	ringPos  int
	wave     []float64
	spectrum []float64
	peaks    []float64
	peakHold []int
}

// NewAnalyzer initializes a new FFT analyzer.
func NewAnalyzer(enabled bool) *Analyzer {
	a := &Analyzer{
		enabled:  enabled,
		wave:     make([]float64, fftSize),
		spectrum: make([]float64, 64),
		peaks:    make([]float64, 64),
		peakHold: make([]int, 64),
	}
	for i := 0; i < fftSize; i++ {
		// Hann window reduces spectral leakage.
		a.window[i] = 0.5 * (1.0 - math.Cos(2.0*math.Pi*float64(i)/float64(fftSize-1)))
	}
	return a
}

// Start begins decoding PCM from url starting at offsetSec.
func (a *Analyzer) Start(url string, offsetSec float64) {
	if !a.enabled || url == "" {
		return
	}
	a.Stop()

	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	args := []string{"-hide_banner", "-loglevel", "error"}
	if offsetSec > 0.5 {
		args = append(args, "-ss", fmt.Sprintf("%.2f", offsetSec))
	}
	args = append(args,
		"-i", url,
		"-vn",
		"-ac", "1",
		"-ar", fmt.Sprintf("%d", sampleRate),
		"-f", "s16le",
		"pipe:1",
	)

	cmd := exec.CommandContext(ctx, ffmpegPath, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return
	}
	if err := cmd.Start(); err != nil {
		cancel()
		return
	}

	a.mu.Lock()
	a.cancel = cancel
	a.cmd = cmd
	a.url = url
	a.active = true
	a.paused = false
	a.posSec = offsetSec
	a.lastSync = time.Now()
	a.mu.Unlock()

	go a.readPCM(ctx, cmd, stdout)
}

// SetPaused pauses or resumes spectrum decay/updates.
func (a *Analyzer) SetPaused(paused bool) {
	a.mu.Lock()
	a.paused = paused
	a.mu.Unlock()
}

// UpdatePosition tracks mpv playback position and restarts the tap if drifted > 2s.
func (a *Analyzer) UpdatePosition(sec float64) {
	a.mu.Lock()
	if !a.active || a.url == "" || a.paused {
		a.posSec = sec
		a.mu.Unlock()
		return
	}
	drift := math.Abs(sec - a.posSec)
	elapsed := time.Since(a.lastSync)
	url := a.url
	a.posSec = sec
	a.mu.Unlock()

	if drift > 2.2 && elapsed > 1200*time.Millisecond {
		a.Start(url, sec)
	}
}

// Stop terminates the active ffmpeg PCM subprocess.
func (a *Analyzer) Stop() {
	a.mu.Lock()
	cancel := a.cancel
	cmd := a.cmd
	a.cancel = nil
	a.cmd = nil
	a.active = false
	a.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

func (a *Analyzer) readPCM(ctx context.Context, cmd *exec.Cmd, r io.ReadCloser) {
	defer func() {
		_ = r.Close()
		_ = cmd.Wait()
	}()

	const chunkSamples = 256
	buf := make([]byte, chunkSamples*2)
	frameDuration := time.Duration(chunkSamples) * time.Second / time.Duration(sampleRate)
	ticker := time.NewTicker(frameDuration)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		a.mu.Lock()
		paused := a.paused
		a.mu.Unlock()
		if paused {
			continue
		}

		_, err := io.ReadFull(r, buf)
		if err != nil {
			return
		}

		a.mu.Lock()
		for i := 0; i < chunkSamples; i++ {
			sample := float64(int16(binary.LittleEndian.Uint16(buf[i*2:i*2+2]))) / 32768.0
			a.ring[a.ringPos] = sample
			a.ringPos = (a.ringPos + 1) % fftSize
		}
		a.posSec += float64(chunkSamples) / float64(sampleRate)
		a.lastSync = time.Now()
		a.computeLocked()
		a.mu.Unlock()
	}
}

func (a *Analyzer) computeLocked() {
	// Extract ordered windowed samples into FFT buffer.
	var data [fftSize]complex128
	for i := 0; i < fftSize; i++ {
		idx := (a.ringPos + i) % fftSize
		s := a.ring[idx]
		a.wave[i] = s
		data[i] = complex(s*a.window[i], 0)
	}
	fftInPlace(data[:])

	numBins := len(a.spectrum)
	mags := ComputeLogBands(data[:], sampleRate, numBins)
	for i := 0; i < numBins; i++ {
		target := mags[i]
		if target > a.spectrum[i] {
			// Fast attack
			a.spectrum[i] = a.spectrum[i]*0.30 + target*0.70
		} else {
			// Smooth decay
			a.spectrum[i] = a.spectrum[i]*0.78 + target*0.22
		}
		if a.spectrum[i] >= a.peaks[i] {
			a.peaks[i] = a.spectrum[i]
			a.peakHold[i] = 10
		} else if a.peakHold[i] > 0 {
			a.peakHold[i]--
		} else {
			a.peaks[i] = math.Max(0, a.peaks[i]-0.03)
		}
	}
}

// Snapshot returns current spectrum bars, peak caps, and waveform samples.
// Calling Snapshot while paused/inactive gently decays bars toward zero.
func (a *Analyzer) Snapshot(bars int) (spectrum []float64, peaks []float64, wave []float64) {
	if bars <= 0 {
		bars = 32
	}
	a.mu.Lock()
	defer a.mu.Unlock()

	if !a.active || a.paused {
		for i := range a.spectrum {
			a.spectrum[i] *= 0.84
			if a.spectrum[i] < 0.005 {
				a.spectrum[i] = 0
			}
			a.peaks[i] = math.Max(0, a.peaks[i]-0.035)
		}
		for i := range a.wave {
			a.wave[i] *= 0.85
		}
	}

	spectrum = resample(a.spectrum, bars)
	peaks = resample(a.peaks, bars)
	wave = make([]float64, len(a.wave))
	copy(wave, a.wave)
	return spectrum, peaks, wave
}

// ComputeLogBands maps an FFT output into numBands logarithmically spaced [0,1] values.
func ComputeLogBands(fft []complex128, sr int, numBands int) []float64 {
	n := len(fft)
	half := n / 2
	out := make([]float64, numBands)
	if half == 0 || numBands <= 0 {
		return out
	}

	binHz := float64(sr) / float64(n)
	logMin := math.Log10(minFreqHz)
	logMax := math.Log10(math.Min(maxFreqHz, float64(sr)/2.0-1))

	for b := 0; b < numBands; b++ {
		f0 := math.Pow(10, logMin+(logMax-logMin)*float64(b)/float64(numBands))
		f1 := math.Pow(10, logMin+(logMax-logMin)*float64(b+1)/float64(numBands))
		i0 := int(math.Floor(f0 / binHz))
		i1 := int(math.Ceil(f1 / binHz))
		if i0 < 1 {
			i0 = 1
		}
		if i1 <= i0 {
			i1 = i0 + 1
		}
		if i1 > half {
			i1 = half
		}

		var maxMag float64
		for i := i0; i < i1; i++ {
			m := cmplx.Abs(fft[i]) / float64(half)
			if m > maxMag {
				maxMag = m
			}
		}
		// Slight tilt compensation so highs stay expressive alongside bass.
		tilt := 1.0 + 0.8*float64(b)/float64(numBands)
		db := 20.0 * math.Log10(maxMag*tilt+1e-6)
		// Map roughly [-58 dB .. -6 dB] into [0 .. 1].
		norm := (db + 58.0) / 52.0
		if norm < 0 {
			norm = 0
		}
		if norm > 1 {
			norm = 1
		}
		out[b] = norm
	}
	return out
}

// fftInPlace computes a radix-2 Cooley-Tukey FFT in place. len(x) must be a power of 2.
func fftInPlace(x []complex128) {
	n := len(x)
	if n <= 1 {
		return
	}
	// Bit-reversal permutation.
	j := 0
	for i := 1; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	// Butterfly stages.
	for size := 2; size <= n; size <<= 1 {
		half := size >> 1
		theta := -2.0 * math.Pi / float64(size)
		wStep := complex(math.Cos(theta), math.Sin(theta))
		for start := 0; start < n; start += size {
			w := complex(1, 0)
			for k := 0; k < half; k++ {
				u := x[start+k]
				t := w * x[start+k+half]
				x[start+k] = u + t
				x[start+k+half] = u - t
				w *= wStep
			}
		}
	}
}

func resample(src []float64, dstLen int) []float64 {
	if len(src) == 0 || dstLen <= 0 {
		return make([]float64, max(dstLen, 0))
	}
	if len(src) == dstLen {
		out := make([]float64, dstLen)
		copy(out, src)
		return out
	}
	out := make([]float64, dstLen)
	scale := float64(len(src)-1) / float64(max(dstLen-1, 1))
	for i := 0; i < dstLen; i++ {
		pos := float64(i) * scale
		lo := int(math.Floor(pos))
		hi := lo + 1
		if hi >= len(src) {
			out[i] = src[lo]
			continue
		}
		frac := pos - float64(lo)
		out[i] = src[lo]*(1-frac) + src[hi]*frac
	}
	return out
}
