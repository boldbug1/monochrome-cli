package lyrics

import (
	"testing"
	"time"

	"monochrome-cli/internal/model"
)

func TestParseLRCAndActiveLineIndex(t *testing.T) {
	raw := `
[ar:Artist]
[00:12.50]First line
[00:05.125]Intro line
[00:20.00][00:40.00]Chorus line
`
	lines := ParseLRC(raw)
	if len(lines) != 4 {
		t.Fatalf("expected 4 parsed lines, got %d", len(lines))
	}
	if lines[0].Text != "Intro line" || lines[0].Time != 5125*time.Millisecond {
		t.Fatalf("unexpected line[0]: %+v", lines[0])
	}
	if lines[1].Text != "First line" || lines[1].Time != 12500*time.Millisecond {
		t.Fatalf("unexpected line[1]: %+v", lines[1])
	}
	if lines[2].Text != "Chorus line" || lines[3].Time != 40*time.Second {
		t.Fatalf("unexpected chorus lines: %+v %+v", lines[2], lines[3])
	}

	if got := ActiveLineIndex(lines, 1*time.Second); got != -1 {
		t.Fatalf("expected -1 before first line, got %d", got)
	}
	if got := ActiveLineIndex(lines, 6*time.Second); got != 0 {
		t.Fatalf("expected 0 at 6s, got %d", got)
	}
	if got := ActiveLineIndex(lines, 20*time.Second); got != 2 {
		t.Fatalf("expected 2 at 20s, got %d", got)
	}
	if got := ActiveLineIndex(lines, 90*time.Second); got != 3 {
		t.Fatalf("expected 3 at 90s, got %d", got)
	}
}

func TestParseLRCOffsetTag(t *testing.T) {
	raw := "[offset:1000]\n[00:05.00]Line\n"
	lines := ParseLRC(raw)
	if len(lines) != 1 || lines[0].Time != 4*time.Second {
		t.Fatalf("expected offset-adjusted 4s timestamp, got %+v", lines)
	}
}

func TestPickBestMatchPrefersMatchingDuration(t *testing.T) {
	track := model.Track{Title: "Last Christmas", Artist: "Wham!", Duration: 262}
	entries := []lrclibEntry{
		{TrackName: "Last Christmas (Live)", ArtistName: "Wham!", Duration: 340, SyncedLyrics: "[00:01.00]wrong"},
		{TrackName: "Last Christmas", ArtistName: "Wham!", Duration: 262, SyncedLyrics: "[00:18.00]right"},
	}
	best := pickBestMatch(entries, track)
	if best == nil || best.Duration != 262 {
		t.Fatalf("expected 262s match, got %+v", best)
	}
}
