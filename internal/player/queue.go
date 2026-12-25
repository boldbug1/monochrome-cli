package player

import (
	"math/rand"
	"sync"

	"monochrome-cli/internal/model"
)

// Queue manages the ordered tracklist, current index, shuffle order, and repeat mode.
type Queue struct {
	mu      sync.RWMutex
	tracks  []model.Track
	current int // index into tracks, or -1 if empty
	shuffle bool
	order   []int // shuffle permutation of indices into tracks
	ordPos  int   // index into order
	repeat  model.RepeatMode
}

// NewQueue creates an empty queue with repeat off.
func NewQueue() *Queue {
	return &Queue{
		current: -1,
		repeat:  model.RepeatOff,
	}
}

// Set replaces the queue contents and positions the cursor at startIdx.
func (q *Queue) Set(tracks []model.Track, startIdx int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.tracks = append([]model.Track(nil), tracks...)
	if len(q.tracks) == 0 {
		q.current = -1
		q.order = nil
		q.ordPos = 0
		return
	}
	if startIdx < 0 || startIdx >= len(q.tracks) {
		startIdx = 0
	}
	q.current = startIdx
	q.rebuildOrderLocked()
}

// Enqueue appends tracks to the end of the queue.
func (q *Queue) Enqueue(tracks ...model.Track) {
	if len(tracks) == 0 {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	wasEmpty := len(q.tracks) == 0
	start := len(q.tracks)
	q.tracks = append(q.tracks, tracks...)
	if wasEmpty {
		q.current = 0
	}
	for i := start; i < len(q.tracks); i++ {
		q.order = append(q.order, i)
	}
}

// PlayNext inserts a track immediately after the current track.
func (q *Queue) PlayNext(track model.Track) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.tracks) == 0 || q.current < 0 {
		q.tracks = []model.Track{track}
		q.current = 0
		q.rebuildOrderLocked()
		return
	}
	insertAt := q.current + 1
	q.tracks = append(q.tracks[:insertAt], append([]model.Track{track}, q.tracks[insertAt:]...)...)
	q.rebuildOrderLocked()
}

// Remove deletes the track at idx, preserving the currently playing track when possible.
func (q *Queue) Remove(idx int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if idx < 0 || idx >= len(q.tracks) {
		return
	}
	q.tracks = append(q.tracks[:idx], q.tracks[idx+1:]...)
	if len(q.tracks) == 0 {
		q.current = -1
		q.order = nil
		q.ordPos = 0
		return
	}
	if idx < q.current {
		q.current--
	} else if idx == q.current && q.current >= len(q.tracks) {
		q.current = len(q.tracks) - 1
	}
	q.rebuildOrderLocked()
}

// MoveUp swaps the track at idx with idx-1.
func (q *Queue) MoveUp(idx int) {
	q.swap(idx, idx-1)
}

// MoveDown swaps the track at idx with idx+1.
func (q *Queue) MoveDown(idx int) {
	q.swap(idx, idx+1)
}

func (q *Queue) swap(a, b int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if a < 0 || a >= len(q.tracks) || b < 0 || b >= len(q.tracks) || a == b {
		return
	}
	q.tracks[a], q.tracks[b] = q.tracks[b], q.tracks[a]
	switch q.current {
	case a:
		q.current = b
	case b:
		q.current = a
	}
	q.rebuildOrderLocked()
}

// Clear empties the queue.
func (q *Queue) Clear() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.tracks = nil
	q.current = -1
	q.order = nil
	q.ordPos = 0
}

// Jump moves the cursor directly to idx and returns that track.
func (q *Queue) Jump(idx int) (model.Track, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if idx < 0 || idx >= len(q.tracks) {
		return model.Track{}, false
	}
	q.current = idx
	if q.shuffle {
		for i, v := range q.order {
			if v == idx {
				q.ordPos = i
				break
			}
		}
	} else {
		q.ordPos = idx
	}
	return q.tracks[q.current], true
}

// Next advances to the next track respecting shuffle and repeat modes.
func (q *Queue) Next(autoAdvance bool) (model.Track, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.tracks) == 0 {
		return model.Track{}, false
	}
	if autoAdvance && q.repeat == model.RepeatOne {
		return q.tracks[q.current], true
	}
	if q.shuffle {
		if len(q.order) != len(q.tracks) {
			q.rebuildOrderLocked()
		}
		if q.ordPos+1 < len(q.order) {
			q.ordPos++
			q.current = q.order[q.ordPos]
			return q.tracks[q.current], true
		}
		if q.repeat == model.RepeatAll {
			q.ordPos = 0
			q.current = q.order[0]
			return q.tracks[q.current], true
		}
		return model.Track{}, false
	}
	if q.current+1 < len(q.tracks) {
		q.current++
		q.ordPos = q.current
		return q.tracks[q.current], true
	}
	if q.repeat == model.RepeatAll {
		q.current = 0
		q.ordPos = 0
		return q.tracks[q.current], true
	}
	return model.Track{}, false
}

// Prev moves to the previous track respecting shuffle and repeat modes.
func (q *Queue) Prev() (model.Track, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.tracks) == 0 {
		return model.Track{}, false
	}
	if q.shuffle {
		if len(q.order) != len(q.tracks) {
			q.rebuildOrderLocked()
		}
		if q.ordPos > 0 {
			q.ordPos--
			q.current = q.order[q.ordPos]
			return q.tracks[q.current], true
		}
		if q.repeat == model.RepeatAll {
			q.ordPos = len(q.order) - 1
			q.current = q.order[q.ordPos]
			return q.tracks[q.current], true
		}
		return q.tracks[q.current], true
	}
	if q.current > 0 {
		q.current--
		q.ordPos = q.current
		return q.tracks[q.current], true
	}
	if q.repeat == model.RepeatAll {
		q.current = len(q.tracks) - 1
		q.ordPos = q.current
		return q.tracks[q.current], true
	}
	return q.tracks[0], true
}

// ToggleShuffle enables/disables shuffle while keeping the current track pinned first.
func (q *Queue) ToggleShuffle() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.shuffle = !q.shuffle
	q.rebuildOrderLocked()
	return q.shuffle
}

// CycleRepeat cycles repeat off -> all -> one -> off.
func (q *Queue) CycleRepeat() model.RepeatMode {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.repeat = model.NextRepeatMode(q.repeat)
	return q.repeat
}

// Snapshot returns a copy of the queue tracks and metadata.
func (q *Queue) Snapshot() (tracks []model.Track, current int, shuffle bool, repeat model.RepeatMode) {
	q.mu.RLock()
	defer q.mu.RUnlock()
	tracks = append([]model.Track(nil), q.tracks...)
	return tracks, q.current, q.shuffle, q.repeat
}

// Current returns the active track if any.
func (q *Queue) Current() (model.Track, bool) {
	q.mu.RLock()
	defer q.mu.RUnlock()
	if q.current < 0 || q.current >= len(q.tracks) {
		return model.Track{}, false
	}
	return q.tracks[q.current], true
}

func (q *Queue) rebuildOrderLocked() {
	n := len(q.tracks)
	if n == 0 {
		q.order = nil
		q.ordPos = 0
		return
	}
	order := make([]int, n)
	for i := 0; i < n; i++ {
		order[i] = i
	}
	if q.shuffle {
		// Pin current track at position 0, Fisher-Yates shuffle the rest.
		if q.current >= 0 && q.current < n {
			order[0], order[q.current] = order[q.current], order[0]
		}
		for i := n - 1; i > 1; i-- {
			j := 1 + rand.Intn(i)
			order[i], order[j] = order[j], order[i]
		}
		q.ordPos = 0
	} else {
		if q.current >= 0 && q.current < n {
			q.ordPos = q.current
		} else {
			q.ordPos = 0
		}
	}
	q.order = order
}
