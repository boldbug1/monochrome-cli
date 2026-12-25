package api

import (
	"encoding/base64"
	"os"
	"strings"
	"testing"
)

func TestDecodeJSONManifest(t *testing.T) {
	payload := `{"mimeType":"audio/flac","codecs":"flac","urls":["https://cdn.example.com/track.flac"]}`
	b64 := base64.StdEncoding.EncodeToString([]byte(payload))

	src, err := DecodeManifest("application/vnd.tidal.bts", b64)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer src.Cleanup()

	if src.URL != "https://cdn.example.com/track.flac" {
		t.Fatalf("got URL %q", src.URL)
	}
	if src.Codec != "flac" {
		t.Fatalf("got codec %q", src.Codec)
	}
	if src.IsDASH {
		t.Fatalf("expected non-DASH source")
	}
}

func TestDecodeDASHManifestCreatesTempFile(t *testing.T) {
	xml := `<?xml version="1.0"?><MPD><Period><AdaptationSet><Representation codecs="flac"><SegmentTemplate media="seg_$Number$.m4s"/></Representation></AdaptationSet></Period></MPD>`
	b64 := base64.StdEncoding.EncodeToString([]byte(xml))

	src, err := DecodeManifest("application/dash+xml", b64)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !src.IsDASH || src.TempManifestPath == "" {
		t.Fatalf("expected DASH temp file, got %+v", src)
	}
	if _, err := os.Stat(src.TempManifestPath); err != nil {
		t.Fatalf("temp file missing: %v", err)
	}
	path := src.TempManifestPath
	src.Cleanup()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected temp file removed after cleanup")
	}
}

func TestDecodeDASHSimpleBaseURL(t *testing.T) {
	xml := `<MPD><Period><AdaptationSet><Representation codecs="mp4a.40.2"><BaseURL>https://cdn.example.com/audio.m4a</BaseURL></Representation></AdaptationSet></Period></MPD>`
	b64 := base64.RawStdEncoding.EncodeToString([]byte(xml))

	src, err := DecodeManifest("application/dash+xml", b64)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(src.URL, "https://cdn.example.com/") {
		t.Fatalf("expected direct BaseURL, got %q", src.URL)
	}
	if src.IsDASH {
		t.Fatalf("expected direct playback without temp file")
	}
}

func TestDecodeEmptyManifestFails(t *testing.T) {
	if _, err := DecodeManifest("application/vnd.tidal.bts", "   "); err == nil {
		t.Fatalf("expected error for empty manifest")
	}
}
