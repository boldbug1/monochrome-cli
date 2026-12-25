package storage

import (
	"testing"

	"monochrome-cli/internal/model"
)

func TestStorePlaylistCRUDAndPersistence(t *testing.T) {
	dir := t.TempDir()
	s, err := New(dir)
	if err != nil {
		t.Fatalf("new store: %v", err)
	}

	pl, err := s.CreatePlaylist("Late Night", "ambient")
	if err != nil {
		t.Fatalf("create playlist: %v", err)
	}
	t1 := model.Track{ID: "a", Title: "Alpha", Artist: "X"}
	t2 := model.Track{ID: "b", Title: "Beta", Artist: "Y"}
	if err := s.AddTrack(pl.ID, t1); err != nil {
		t.Fatalf("add track 1: %v", err)
	}
	if err := s.AddTrack(pl.ID, t2); err != nil {
		t.Fatalf("add track 2: %v", err)
	}
	if err := s.MoveTrackUp(pl.ID, 1); err != nil {
		t.Fatalf("move track up: %v", err)
	}
	if err := s.RenamePlaylist(pl.ID, "After Hours"); err != nil {
		t.Fatalf("rename playlist: %v", err)
	}

	// Reload from disk and verify atomic persistence.
	s2, err := New(dir)
	if err != nil {
		t.Fatalf("reload store: %v", err)
	}
	pls := s2.Playlists()
	if len(pls) != 1 || pls[0].Name != "After Hours" {
		t.Fatalf("unexpected playlists after reload: %+v", pls)
	}
	if len(pls[0].Tracks) != 2 || pls[0].Tracks[0].ID != "b" {
		t.Fatalf("expected reordered tracks [b, a], got %+v", pls[0].Tracks)
	}

	if err := s2.RemoveTrack(pl.ID, 0); err != nil {
		t.Fatalf("remove track: %v", err)
	}
	if err := s2.DeletePlaylist(pl.ID); err != nil {
		t.Fatalf("delete playlist: %v", err)
	}
	if len(s2.Playlists()) != 0 {
		t.Fatalf("expected 0 playlists after delete")
	}
}
