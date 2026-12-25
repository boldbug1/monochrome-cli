package lyrics

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"monochrome-cli/internal/model"
)

const lrclibBase = "https://lrclib.net/api"

var (
	lrcLineRe   = regexp.MustCompile(`\[(\d{1,2}):(\d{2})(?:\.(\d{1,3}))?\]`)
	lrcOffsetRe = regexp.MustCompile(`^\[offset:\s*([+-]?\d+)\s*\]$`)
)

// Client fetches synced and plain lyrics from LRCLIB.
type Client struct {
	httpClient *http.Client
	baseURL    string
}

// NewClient creates a new LRCLIB client.
func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 8 * time.Second},
		baseURL:    lrclibBase,
	}
}

type lrclibEntry struct {
	ID           int     `json:"id"`
	TrackName    string  `json:"trackName"`
	ArtistName   string  `json:"artistName"`
	AlbumName    string  `json:"albumName"`
	Duration     float64 `json:"duration"`
	SyncedLyrics string  `json:"syncedLyrics"`
	PlainLyrics  string  `json:"plainLyrics"`
}

// Fetch retrieves lyrics for the given track, preferring synced LRC lines.
func (c *Client) Fetch(ctx context.Context, track model.Track) (*model.LyricsResult, error) {
	entry, err := c.getExact(ctx, track)
	if err != nil || entry == nil {
		entry, err = c.searchFallback(ctx, track)
		if err != nil {
			return nil, err
		}
	}
	if entry == nil {
		return &model.LyricsResult{
			TrackID: track.ID,
			Source:  "lrclib.net",
			Error:   "No lyrics found",
		}, nil
	}
	if strings.TrimSpace(entry.SyncedLyrics) != "" {
		lines := ParseLRC(entry.SyncedLyrics)
		if len(lines) > 0 {
			return &model.LyricsResult{
				TrackID: track.ID,
				Synced:  true,
				Lines:   lines,
				Source:  "lrclib.net",
			}, nil
		}
	}
	if strings.TrimSpace(entry.PlainLyrics) != "" {
		lines := ParsePlain(entry.PlainLyrics)
		return &model.LyricsResult{
			TrackID: track.ID,
			Synced:  false,
			Lines:   lines,
			Source:  "lrclib.net",
		}, nil
	}
	return &model.LyricsResult{
		TrackID: track.ID,
		Source:  "lrclib.net",
		Error:   "No lyrics found",
	}, nil
}

func (c *Client) getExact(ctx context.Context, track model.Track) (*lrclibEntry, error) {
	params := url.Values{}
	params.Set("track_name", track.Title)
	params.Set("artist_name", track.Artist)
	if track.Album != "" {
		params.Set("album_name", track.Album)
	}
	if track.Duration > 0 {
		params.Set("duration", strconv.Itoa(track.Duration))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/get?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "monochrome-cli/0.1")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("lrclib HTTP %d", resp.StatusCode)
	}
	var entry lrclibEntry
	if err := json.NewDecoder(resp.Body).Decode(&entry); err != nil {
		return nil, err
	}
	return &entry, nil
}

func (c *Client) searchFallback(ctx context.Context, track model.Track) (*lrclibEntry, error) {
	q := strings.TrimSpace(track.Artist + " " + track.Title)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/search?q="+url.QueryEscape(q), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "monochrome-cli/0.1")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("lrclib search HTTP %d", resp.StatusCode)
	}
	var entries []lrclibEntry
	if err := json.NewDecoder(resp.Body).Decode(&entries); err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, nil
	}
	return pickBestMatch(entries, track), nil
}

func pickBestMatch(entries []lrclibEntry, track model.Track) *lrclibEntry {
	wantTitle := strings.ToLower(strings.TrimSpace(track.Title))
	wantArtist := strings.ToLower(strings.TrimSpace(track.Artist))

	bestIdx := 0
	bestScore := -10000
	for i := range entries {
		e := entries[i]
		score := 0

		// Duration accuracy is the #1 signal for keeping synced lyrics aligned.
		if track.Duration > 0 && e.Duration > 0 {
			diff := e.Duration - float64(track.Duration)
			if diff < 0 {
				diff = -diff
			}
			switch {
			case diff <= 2:
				score += 100
			case diff <= 5:
				score += 65
			case diff <= 10:
				score += 20
			case diff > 15:
				score -= 90
			}
		}

		gt := strings.ToLower(strings.TrimSpace(e.TrackName))
		ga := strings.ToLower(strings.TrimSpace(e.ArtistName))
		if wantTitle != "" {
			if gt == wantTitle {
				score += 45
			} else if strings.Contains(gt, wantTitle) || strings.Contains(wantTitle, gt) {
				score += 20
			}
		}
		if wantArtist != "" {
			if ga == wantArtist {
				score += 35
			} else if strings.Contains(ga, wantArtist) || strings.Contains(wantArtist, ga) {
				score += 15
			}
		}

		if strings.TrimSpace(e.SyncedLyrics) != "" {
			score += 30
		} else if strings.TrimSpace(e.PlainLyrics) != "" {
			score += 10
		}

		if score > bestScore {
			bestScore = score
			bestIdx = i
		}
	}
	return &entries[bestIdx]
}

// ParseLRC parses LRC timestamped lyrics into sorted LyricLines.
// Respects the standard [offset:+/-ms] header tag when present.
func ParseLRC(lrc string) []model.LyricLine {
	var offset time.Duration
	rawLines := strings.Split(lrc, "\n")
	for _, rl := range rawLines {
		rl = strings.TrimSpace(rl)
		if m := lrcOffsetRe.FindStringSubmatch(rl); len(m) == 2 {
			if ms, err := strconv.Atoi(m[1]); err == nil {
				offset = time.Duration(ms) * time.Millisecond
			}
		}
	}

	var lines []model.LyricLine
	for _, rawLine := range rawLines {
		rawLine = strings.TrimSpace(rawLine)
		if rawLine == "" {
			continue
		}
		matches := lrcLineRe.FindAllStringSubmatchIndex(rawLine, -1)
		if len(matches) == 0 {
			continue
		}
		text := strings.TrimSpace(rawLine[matches[len(matches)-1][1]:])
		for _, m := range matches {
			min, _ := strconv.Atoi(rawLine[m[2]:m[3]])
			sec, _ := strconv.Atoi(rawLine[m[4]:m[5]])
			ms := 0
			if m[6] >= 0 && m[7] >= 0 {
				frac := rawLine[m[6]:m[7]]
				val, _ := strconv.Atoi(frac)
				switch len(frac) {
				case 1:
					ms = val * 100
				case 2:
					ms = val * 10
				default:
					ms = val
				}
			}
			// Positive LRC offset shifts timestamps earlier (shown sooner).
			ts := time.Duration(min)*time.Minute + time.Duration(sec)*time.Second + time.Duration(ms)*time.Millisecond - offset
			if ts < 0 {
				ts = 0
			}
			lines = append(lines, model.LyricLine{Time: ts, Text: text})
		}
	}
	sort.SliceStable(lines, func(i, j int) bool {
		return lines[i].Time < lines[j].Time
	})
	return lines
}

// ParsePlain splits plain lyrics into LyricLines with zero timestamps.
func ParsePlain(text string) []model.LyricLine {
	raw := strings.Split(text, "\n")
	lines := make([]model.LyricLine, 0, len(raw))
	for _, l := range raw {
		lines = append(lines, model.LyricLine{Text: strings.TrimRight(l, "\r")})
	}
	return lines
}

// ActiveLineIndex returns the index of the active lyric line at position using binary search.
// Returns -1 if lines is empty or position precedes the first line.
func ActiveLineIndex(lines []model.LyricLine, position time.Duration) int {
	if len(lines) == 0 {
		return -1
	}
	idx := sort.Search(len(lines), func(i int) bool {
		return lines[i].Time > position
	}) - 1
	return idx
}
