package api

import (
	"testing"
)

func TestParseV2TracksPayload(t *testing.T) {
	body := []byte(`{
		"tracks": [{
			"id": "x:C0WSxFwCpPpm4bkO58QJjYPaapKAUU1BxE92SIg4Mb0",
			"trackId": "x:C0WSxFwCpPpm4bkO58QJjYPaapKAUU1BxE92SIg4Mb0",
			"title": "idfc",
			"albumTitle": "deadroses",
			"releaseId": "x:oAna_cf9-4TUfLbIFH4Y260VLg9EuQoFTLYeMml_3AQ",
			"artistNames": ["blackbear"],
			"duration": 245172,
			"releaseDate": "2015-02-14T00:00:00.000Z"
		}]
	}`)
	tracks := parseTracksPayload(body)
	if len(tracks) != 1 {
		t.Fatalf("expected 1 track, got %d", len(tracks))
	}
	tr := tracks[0]
	if tr.Title != "idfc" || tr.Artist != "blackbear" || tr.Album != "deadroses" {
		t.Fatalf("unexpected track: %+v", tr)
	}
	if tr.Duration != 245 {
		t.Fatalf("expected duration normalized to 245s, got %d", tr.Duration)
	}
	if tr.Year != 2015 {
		t.Fatalf("expected year 2015, got %d", tr.Year)
	}
}

func TestParseSessionInput(t *testing.T) {
	// JSON from localStorage
	tok, exp := ParseSessionInput(`{"session":"abc123","expires":1893456000}`)
	if tok != "abc123" || exp != 1893456000 {
		t.Fatalf("JSON parse failed: tok=%q exp=%d", tok, exp)
	}

	// Full stream URL
	tok, exp = ParseSessionInput(`https://apiv2.monochrome.st/listen/x%3A123?q=lossless&s=xyz789`)
	if tok != "xyz789" || exp != 0 {
		t.Fatalf("URL parse failed: tok=%q exp=%d", tok, exp)
	}

	// Plain raw token with quotes
	tok, _ = ParseSessionInput(`"raw_tok_42"`)
	if tok != "raw_tok_42" {
		t.Fatalf("raw parse failed: tok=%q", tok)
	}
}
