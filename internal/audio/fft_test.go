package audio

import (
	"math"
	"testing"
)

func TestFFTPeakDetection(t *testing.T) {
	const targetHz = 440.0
	buf := make([]complex128, fftSize)
	for i := 0; i < fftSize; i++ {
		w := 0.5 * (1.0 - math.Cos(2.0*math.Pi*float64(i)/float64(fftSize-1)))
		s := math.Sin(2.0 * math.Pi * targetHz * float64(i) / float64(sampleRate))
		buf[i] = complex(s*w, 0)
	}

	fftInPlace(buf)
	bands := ComputeLogBands(buf, sampleRate, 32)
	if len(bands) != 32 {
		t.Fatalf("expected 32 bands, got %d", len(bands))
	}

	maxIdx := 0
	for i, v := range bands {
		if v < 0 || v > 1 {
			t.Fatalf("band %d out of [0,1]: %f", i, v)
		}
		if v > bands[maxIdx] {
			maxIdx = i
		}
	}
	if bands[maxIdx] < 0.7 {
		t.Fatalf("expected strong peak for 440Hz sine, got %f at band %d", bands[maxIdx], maxIdx)
	}
	// 440 Hz should sit in the lower-mid bands (roughly 10..15 out of 32 for 60Hz..10kHz log scale).
	if maxIdx < 8 || maxIdx > 17 {
		t.Fatalf("unexpected peak band %d for 440Hz", maxIdx)
	}
}

func TestAnalyzerPauseDecay(t *testing.T) {
	a := NewAnalyzer(false)
	a.spectrum[0] = 0.9
	a.peaks[0] = 0.95
	spec, peaks, _ := a.Snapshot(16)
	if len(spec) != 16 || len(peaks) != 16 {
		t.Fatalf("unexpected snapshot lengths: %d %d", len(spec), len(peaks))
	}
	if spec[0] >= 0.9 {
		t.Fatalf("expected spectrum decay when inactive, got %f", spec[0])
	}
}
