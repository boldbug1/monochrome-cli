package player

import (
	"testing"

	"monochrome-cli/internal/model"
)

func sampleTracks() []model.Track {
	return []model.Track{
		{ID: "1", Title: "One"},
		{ID: "2", Title: "Two"},
		{ID: "3", Title: "Three"},
		{ID: "4", Title: "Four"},
	}
}

func TestQueueNextRepeatModes(t *testing.T) {
	q := NewQueue()
	q.Set(sampleTracks(), 2) // "Three"

	// RepeatOff: 3 -> 4 -> stop
	tr, ok := q.Next(true)
	if !ok || tr.ID != "4" {
		t.Fatalf("expected track 4, got %+v ok=%v", tr, ok)
	}
	if _, ok := q.Next(true); ok {
		t.Fatalf("expected end of queue with RepeatOff")
	}

	// RepeatAll: wraps 4 -> 1
	q.CycleRepeat() // all
	tr, ok = q.Next(true)
	if !ok || tr.ID != "1" {
		t.Fatalf("expected wrap to track 1, got %+v ok=%v", tr, ok)
	}

	// RepeatOne: stays on 1 on autoAdvance
	q.CycleRepeat() // one
	tr, ok = q.Next(true)
	if !ok || tr.ID != "1" {
		t.Fatalf("expected RepeatOne to stay on 1, got %+v ok=%v", tr, ok)
	}
}

func TestQueueShuffleKeepsCurrent(t *testing.T) {
	q := NewQueue()
	q.Set(sampleTracks(), 1) // "Two"
	if !q.ToggleShuffle() {
		t.Fatalf("expected shuffle enabled")
	}
	cur, ok := q.Current()
	if !ok || cur.ID != "2" {
		t.Fatalf("expected current track pinned to 2, got %+v", cur)
	}
}

func TestQueueRemoveAndReorder(t *testing.T) {
	q := NewQueue()
	q.Set(sampleTracks(), 2) // "Three"
	q.Remove(0)              // Remove "One"; current index should shift to 1 ("Three")
	cur, _ := q.Current()
	if cur.ID != "3" {
		t.Fatalf("expected current track 3 after removing index 0, got %s", cur.ID)
	}
	q.MoveUp(1) // "Three" moves to index 0
	tracks, curIdx, _, _ := q.Snapshot()
	if curIdx != 0 || tracks[0].ID != "3" {
		t.Fatalf("expected track 3 moved to 0 with curIdx=0, got curIdx=%d id=%s", curIdx, tracks[0].ID)
	}
}
