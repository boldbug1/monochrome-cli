package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"monochrome-cli/internal/model"
)

// Client communicates with Monochrome v2 (apiv2.monochrome.st) and
// legacy HiFi-compatible API instances with automatic failover.
type Client struct {
	mu           sync.RWMutex
	httpClient   *http.Client
	activeURL    string
	sessionToken string
	instances    []model.Instance
}

// NewClient creates a new API client configured with the active instance and fallbacks.
func NewClient(activeURL string, instances []model.Instance) *Client {
	return &Client{
		httpClient: &http.Client{Timeout: 10 * time.Second},
		activeURL:  strings.TrimRight(strings.TrimSpace(activeURL), "/"),
		instances:  append([]model.Instance(nil), instances...),
	}
}

// SetSessionToken configures an optional user-supplied playback session token (?s=...)
// required by apiv2.monochrome.st stream endpoints.
func (c *Client) SetSessionToken(token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sessionToken = strings.TrimSpace(token)
}

// SessionToken returns the currently configured playback session token.
func (c *Client) SessionToken() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.sessionToken
}

func isV2Base(base string) bool {
	u := strings.ToLower(base)
	return strings.Contains(u, "apiv2.monochrome.st") || strings.Contains(u, "apiv2n2.monochrome.st")
}

// SetActiveURL updates the preferred primary instance URL.
func (c *Client) SetActiveURL(u string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.activeURL = strings.TrimRight(strings.TrimSpace(u), "/")
}

// SetInstances replaces the known fallback instance list.
func (c *Client) SetInstances(instances []model.Instance) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.instances = append([]model.Instance(nil), instances...)
}

// ActiveURL returns the current primary instance URL.
func (c *Client) ActiveURL() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.activeURL
}

func (c *Client) orderedBases() []string {
	c.mu.RLock()
	defer c.mu.RUnlock()

	seen := make(map[string]bool)
	var out []string
	if c.activeURL != "" {
		out = append(out, c.activeURL)
		seen[c.activeURL] = true
	}
	for _, inst := range c.instances {
		u := strings.TrimRight(strings.TrimSpace(inst.URL), "/")
		if u != "" && !seen[u] {
			out = append(out, u)
			seen[u] = true
		}
	}
	return out
}

func (c *Client) getWithFailover(ctx context.Context, pathAndQuery string) ([]byte, string, error) {
	bases := c.orderedBases()
	if len(bases) == 0 {
		return nil, "", errors.New("no API instances configured")
	}

	var lastErr error
	for _, base := range bases {
		fullURL := base + pathAndQuery
		body, status, err := c.doGet(ctx, fullURL)
		if err != nil {
			lastErr = fmt.Errorf("%s: %w", base, err)
			continue
		}
		if status >= 400 {
			lastErr = fmt.Errorf("%s: HTTP %d", base, status)
			continue
		}
		return body, base, nil
	}

	if lastErr == nil {
		lastErr = errors.New("all API instances failed")
	}
	return nil, "", lastErr
}

func (c *Client) doGet(ctx context.Context, fullURL string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", "monochrome-cli/0.1")
	req.Header.Set("Accept", "application/json")
	if isV2Base(fullURL) {
		req.Header.Set("Origin", "https://monochrome.st")
		req.Header.Set("Referer", "https://monochrome.st/")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	body, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if readErr != nil {
		return nil, resp.StatusCode, readErr
	}
	return body, resp.StatusCode, nil
}

// ProbeInstance checks reachability and latency of an instance URL.
func (c *Client) ProbeInstance(ctx context.Context, rawURL string) (int64, bool) {
	base := strings.TrimRight(strings.TrimSpace(rawURL), "/")
	if base == "" {
		return 0, false
	}
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	probePath := "/search/?s=monochrome"
	if isV2Base(base) {
		probePath = "/catalog/search?q=monochrome"
	}

	start := time.Now()
	_, status, err := c.doGet(probeCtx, base+probePath)
	ms := time.Since(start).Milliseconds()
	if err == nil && status >= 200 && status < 400 {
		return ms, true
	}
	return ms, false
}

// SearchTracks queries tracks matching the search text.
func (c *Client) SearchTracks(ctx context.Context, query string, limit int) ([]model.Track, error) {
	if limit <= 0 {
		limit = 30
	}
	var lastErr error
	for _, base := range c.orderedBases() {
		var u string
		if isV2Base(base) {
			u = fmt.Sprintf("%s/catalog/search/tracks?q=%s&limit=%d", base, url.QueryEscape(query), limit)
		} else {
			u = fmt.Sprintf("%s/search/?s=%s", base, url.QueryEscape(query))
		}
		body, status, err := c.doGet(ctx, u)
		if err != nil || status >= 400 {
			if err != nil {
				lastErr = fmt.Errorf("%s: %w", base, err)
			} else {
				lastErr = fmt.Errorf("%s: HTTP %d", base, status)
			}
			continue
		}
		tracks := parseTracksPayload(body)
		if len(tracks) == 0 && isV2Base(base) {
			// Fallback to unified /catalog/search endpoint.
			if b2, st2, e2 := c.doGet(ctx, base+"/catalog/search?q="+url.QueryEscape(query)); e2 == nil && st2 < 400 {
				tracks = parseTracksPayload(b2)
			}
		}
		if limit > 0 && len(tracks) > limit {
			tracks = tracks[:limit]
		}
		return tracks, nil
	}
	if lastErr == nil {
		lastErr = errors.New("no API instances configured")
	}
	return nil, lastErr
}

// SearchAlbums queries albums/releases matching the search text.
func (c *Client) SearchAlbums(ctx context.Context, query string, limit int) ([]model.Album, error) {
	if limit <= 0 {
		limit = 30
	}
	var lastErr error
	for _, base := range c.orderedBases() {
		var u string
		if isV2Base(base) {
			u = fmt.Sprintf("%s/catalog/search/releases?q=%s&limit=%d", base, url.QueryEscape(query), limit)
		} else {
			u = fmt.Sprintf("%s/search/?al=%s", base, url.QueryEscape(query))
		}
		body, status, err := c.doGet(ctx, u)
		if err != nil || status >= 400 {
			if err != nil {
				lastErr = fmt.Errorf("%s: %w", base, err)
			} else {
				lastErr = fmt.Errorf("%s: HTTP %d", base, status)
			}
			continue
		}
		albums := parseAlbumsPayload(body)
		if len(albums) == 0 && isV2Base(base) {
			if b2, st2, e2 := c.doGet(ctx, base+"/catalog/search?q="+url.QueryEscape(query)); e2 == nil && st2 < 400 {
				albums = parseAlbumsPayload(b2)
			}
		}
		if limit > 0 && len(albums) > limit {
			albums = albums[:limit]
		}
		return albums, nil
	}
	if lastErr == nil {
		lastErr = errors.New("no API instances configured")
	}
	return nil, lastErr
}

// SearchArtists queries artists matching the search text.
func (c *Client) SearchArtists(ctx context.Context, query string, limit int) ([]model.Artist, error) {
	if limit <= 0 {
		limit = 30
	}
	var lastErr error
	for _, base := range c.orderedBases() {
		var u string
		if isV2Base(base) {
			u = fmt.Sprintf("%s/catalog/search/artists?q=%s&limit=%d", base, url.QueryEscape(query), limit)
		} else {
			u = fmt.Sprintf("%s/search/?a=%s", base, url.QueryEscape(query))
		}
		body, status, err := c.doGet(ctx, u)
		if err != nil || status >= 400 {
			if err != nil {
				lastErr = fmt.Errorf("%s: %w", base, err)
			} else {
				lastErr = fmt.Errorf("%s: HTTP %d", base, status)
			}
			continue
		}
		artists := parseArtistsPayload(body)
		if len(artists) == 0 && isV2Base(base) {
			if b2, st2, e2 := c.doGet(ctx, base+"/catalog/search?q="+url.QueryEscape(query)); e2 == nil && st2 < 400 {
				artists = parseArtistsPayload(b2)
			}
		}
		if limit > 0 && len(artists) > limit {
			artists = artists[:limit]
		}
		return artists, nil
	}
	if lastErr == nil {
		lastErr = errors.New("no API instances configured")
	}
	return nil, lastErr
}

// GetAlbum fetches album/release metadata and tracklist.
func (c *Client) GetAlbum(ctx context.Context, albumID string) (*model.Album, error) {
	var body []byte
	var err error
	for _, base := range c.orderedBases() {
		var u string
		if isV2Base(base) {
			u = base + "/catalog/releases/" + url.PathEscape(albumID)
		} else {
			u = base + "/album/?id=" + url.QueryEscape(albumID)
		}
		b, status, e := c.doGet(ctx, u)
		if e != nil || status >= 400 {
			if e != nil {
				err = fmt.Errorf("%s: %w", base, e)
			} else {
				err = fmt.Errorf("%s: HTTP %d", base, status)
			}
			continue
		}
		body = b
		err = nil
		break
	}
	if err != nil {
		return nil, err
	}
	root := unwrapData(body)
	album := model.Album{ID: albumID}
	if obj, ok := root.(map[string]any); ok {
		album = parseAlbumMap(obj)
		if album.ID == "" {
			album.ID = albumID
		}
		tracks := findTrackSlice(obj)
		for i := range tracks {
			if tracks[i].Album == "" {
				tracks[i].Album = album.Title
			}
			if tracks[i].AlbumID == "" {
				tracks[i].AlbumID = album.ID
			}
			if tracks[i].CoverID == "" {
				tracks[i].CoverID = album.CoverID
			}
		}
		album.Tracks = tracks
	}
	return &album, nil
}

// GetArtist fetches artist metadata, top tracks, and albums.
func (c *Client) GetArtist(ctx context.Context, artistID string) (*model.Artist, error) {
	var body []byte
	var err error
	for _, base := range c.orderedBases() {
		var u string
		if isV2Base(base) {
			u = base + "/catalog/artists/" + url.PathEscape(artistID)
		} else {
			u = base + "/artist/?id=" + url.QueryEscape(artistID)
		}
		b, status, e := c.doGet(ctx, u)
		if e != nil || status >= 400 {
			if e != nil {
				err = fmt.Errorf("%s: %w", base, e)
			} else {
				err = fmt.Errorf("%s: HTTP %d", base, status)
			}
			continue
		}
		body = b
		err = nil
		break
	}
	if err != nil {
		return nil, err
	}
	root := unwrapData(body)
	artist := model.Artist{ID: artistID}
	if obj, ok := root.(map[string]any); ok {
		artist = parseArtistMap(obj)
		if artist.ID == "" {
			artist.ID = artistID
		}
		artist.TopTracks = findTrackSlice(obj)
		artist.Albums = findAlbumSlice(obj)
	} else if arr, ok := root.([]any); ok {
		for _, elem := range arr {
			if m, ok := elem.(map[string]any); ok {
				if artist.Name == "" {
					if n := strField(m, "name"); n != "" {
						artist.Name = n
					}
				}
				if ts := findTrackSlice(m); len(ts) > 0 && len(artist.TopTracks) == 0 {
					artist.TopTracks = ts
				}
				if as := findAlbumSlice(m); len(as) > 0 && len(artist.Albums) == 0 {
					artist.Albums = as
				}
			}
		}
	}
	return &artist, nil
}

// GetStream fetches and decodes a playable stream URL or manifest for a track ID.
func (c *Client) GetStream(ctx context.Context, trackID string, quality model.Quality) (*StreamSource, error) {
	if quality == "" {
		quality = model.QualityLossless
	}
	bases := c.orderedBases()
	if len(bases) == 0 {
		return nil, errors.New("no API instances configured")
	}
	tok := c.SessionToken()

	var lastErr error
	for _, base := range bases {
		if isV2Base(base) {
			qParam := "lossless"
			if quality == model.QualityHigh {
				qParam = "high"
			}
			streamURL := fmt.Sprintf("%s/listen/%s?q=%s", base, url.PathEscape(trackID), qParam)
			if tok != "" {
				streamURL += "&s=" + url.QueryEscape(tok)
			}
			// Quick Range probe so we surface 401 session errors cleanly in the UI.
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, streamURL, nil)
			if err != nil {
				lastErr = err
				continue
			}
			req.Header.Set("Range", "bytes=0-0")
			req.Header.Set("User-Agent", "monochrome-cli/0.1")
			req.Header.Set("Origin", "https://monochrome.st")
			req.Header.Set("Referer", "https://monochrome.st/")
			resp, err := c.httpClient.Do(req)
			if err != nil {
				lastErr = fmt.Errorf("%s: %w", base, err)
				continue
			}
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusUnauthorized {
				lastErr = ErrSessionRequired
				continue
			}
			if resp.StatusCode >= 400 {
				lastErr = fmt.Errorf("%s: HTTP %d", base, resp.StatusCode)
				continue
			}
			return &StreamSource{
				URL:      streamURL,
				MimeType: resp.Header.Get("Content-Type"),
				Codec:    string(quality),
			}, nil
		}

		q := url.QueryEscape(trackID) + "&quality=" + url.QueryEscape(string(quality))
		body, status, err := c.doGet(ctx, base+"/track/?id="+q)
		if err != nil || status >= 400 {
			if err != nil {
				lastErr = fmt.Errorf("%s: %w", base, err)
			} else {
				lastErr = fmt.Errorf("%s: HTTP %d", base, status)
			}
			continue
		}
		src, err := parseStreamResponse(body)
		if err != nil {
			lastErr = err
			continue
		}
		return src, nil
	}
	return nil, lastErr
}

// CoverURL builds a Tidal CDN cover art URL from a cover UUID.
func CoverURL(coverID string, size int) string {
	coverID = strings.TrimSpace(coverID)
	if coverID == "" {
		return ""
	}
	if size <= 0 {
		size = 640
	}
	path := strings.ReplaceAll(coverID, "-", "/")
	return fmt.Sprintf("https://resources.tidal.com/images/%s/%dx%d.jpg", path, size, size)
}

func parseStreamResponse(body []byte) (*StreamSource, error) {
	// Try direct manifest fields inside root or data wrapper.
	var candidates []map[string]any
	var raw any
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("parse stream JSON: %w", err)
	}
	collectMaps(raw, &candidates, 0)

	for _, m := range candidates {
		if manifest, ok := m["manifest"].(string); ok && manifest != "" {
			mime := strField(m, "manifestMimeType")
			src, err := DecodeManifest(mime, manifest)
			if err != nil {
				return nil, err
			}
			if src.Codec == "" {
				src.Codec = strField(m, "audioQuality")
			}
			return src, nil
		}
		if directURL := strField(m, "OriginalTrackUrl"); directURL != "" {
			return &StreamSource{
				URL:      directURL,
				MimeType: "audio/flac",
				Codec:    strField(m, "audioQuality"),
			}, nil
		}
		if urls, ok := m["urls"].([]any); ok && len(urls) > 0 {
			if u, ok := urls[0].(string); ok && strings.HasPrefix(u, "http") {
				return &StreamSource{URL: u, MimeType: strField(m, "mimeType"), Codec: strField(m, "codecs")}, nil
			}
		}
	}
	return nil, errors.New("no playable stream manifest found in API response")
}

func collectMaps(v any, out *[]map[string]any, depth int) {
	if depth > 4 {
		return
	}
	switch x := v.(type) {
	case map[string]any:
		*out = append(*out, x)
		if d, ok := x["data"]; ok {
			collectMaps(d, out, depth+1)
		}
		if p, ok := x["playback"]; ok {
			collectMaps(p, out, depth+1)
		}
	case []any:
		for _, elem := range x {
			collectMaps(elem, out, depth+1)
		}
	}
}

func unwrapData(body []byte) any {
	var raw any
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil
	}
	if m, ok := raw.(map[string]any); ok {
		if d, exists := m["data"]; exists && d != nil {
			return d
		}
	}
	return raw
}

func parseTracksPayload(body []byte) []model.Track {
	root := unwrapData(body)
	switch x := root.(type) {
	case []any:
		return sliceToTracks(x)
	case map[string]any:
		return findTrackSlice(x)
	}
	return nil
}

func parseAlbumsPayload(body []byte) []model.Album {
	root := unwrapData(body)
	switch x := root.(type) {
	case []any:
		return sliceToAlbums(x)
	case map[string]any:
		return findAlbumSlice(x)
	}
	return nil
}

func parseArtistsPayload(body []byte) []model.Artist {
	root := unwrapData(body)
	switch x := root.(type) {
	case []any:
		return sliceToArtists(x)
	case map[string]any:
		return findArtistSlice(x)
	}
	return nil
}

func findTrackSlice(m map[string]any) []model.Track {
	for _, key := range []string{"items", "tracks", "topTracks"} {
		if raw, ok := m[key]; ok {
			switch v := raw.(type) {
			case []any:
				if ts := sliceToTracks(v); len(ts) > 0 {
					return ts
				}
			case map[string]any:
				if items, ok := v["items"].([]any); ok {
					if ts := sliceToTracks(items); len(ts) > 0 {
						return ts
					}
				}
			}
		}
	}
	return nil
}

func findAlbumSlice(m map[string]any) []model.Album {
	for _, key := range []string{"releases", "albums", "items"} {
		if raw, ok := m[key]; ok {
			switch v := raw.(type) {
			case []any:
				if as := sliceToAlbums(v); len(as) > 0 {
					return as
				}
			case map[string]any:
				if items, ok := v["items"].([]any); ok {
					if as := sliceToAlbums(items); len(as) > 0 {
						return as
					}
				}
			}
		}
	}
	return nil
}

func findArtistSlice(m map[string]any) []model.Artist {
	for _, key := range []string{"artists", "items"} {
		if raw, ok := m[key]; ok {
			switch v := raw.(type) {
			case []any:
				if as := sliceToArtists(v); len(as) > 0 {
					return as
				}
			case map[string]any:
				if items, ok := v["items"].([]any); ok {
					if as := sliceToArtists(items); len(as) > 0 {
						return as
					}
				}
			}
		}
	}
	return nil
}

func sliceToTracks(items []any) []model.Track {
	out := make([]model.Track, 0, len(items))
	for _, elem := range items {
		m, ok := elem.(map[string]any)
		if !ok {
			continue
		}
		if inner, ok := m["item"].(map[string]any); ok {
			m = inner
		}
		t := parseTrackMap(m)
		if t.ID != "" && t.Title != "" {
			out = append(out, t)
		}
	}
	return out
}

func sliceToAlbums(items []any) []model.Album {
	out := make([]model.Album, 0, len(items))
	for _, elem := range items {
		m, ok := elem.(map[string]any)
		if !ok {
			continue
		}
		if inner, ok := m["item"].(map[string]any); ok {
			m = inner
		}
		a := parseAlbumMap(m)
		if a.ID != "" && a.Title != "" {
			out = append(out, a)
		}
	}
	return out
}

func sliceToArtists(items []any) []model.Artist {
	out := make([]model.Artist, 0, len(items))
	for _, elem := range items {
		m, ok := elem.(map[string]any)
		if !ok {
			continue
		}
		if inner, ok := m["item"].(map[string]any); ok {
			m = inner
		}
		a := parseArtistMap(m)
		if a.ID != "" && a.Name != "" {
			out = append(out, a)
		}
	}
	return out
}

func parseTrackMap(m map[string]any) model.Track {
	id := idField(m, "id")
	if id == "" {
		id = idField(m, "trackId")
	}
	dur := intField(m, "duration")
	// Monochrome v2 API returns track duration in milliseconds.
	if dur > 10000 {
		dur = dur / 1000
	}
	t := model.Track{
		ID:          id,
		Title:       strField(m, "title"),
		Duration:    dur,
		Quality:     strField(m, "audioQuality"),
		TrackNumber: intField(m, "trackNumber"),
		ISRC:        strField(m, "isrc"),
	}
	t.Artist, t.ArtistID = extractArtist(m)
	if t.Artist == "" {
		if names, ok := m["artistNames"].([]any); ok && len(names) > 0 {
			parts := make([]string, 0, len(names))
			for _, n := range names {
				if s, ok := n.(string); ok && s != "" {
					parts = append(parts, s)
				}
			}
			t.Artist = strings.Join(parts, ", ")
		}
	}
	if alb, ok := m["album"].(map[string]any); ok {
		t.Album = strField(alb, "title")
		t.AlbumID = idField(alb, "id")
		t.CoverID = strField(alb, "cover")
	}
	if t.Album == "" {
		t.Album = strField(m, "albumTitle")
	}
	if t.AlbumID == "" {
		t.AlbumID = idField(m, "releaseId")
	}
	if t.CoverID == "" {
		t.CoverID = strField(m, "artwork")
	}
	if t.Year == 0 {
		if rd := strField(m, "releaseDate"); len(rd) >= 4 {
			t.Year, _ = strconv.Atoi(rd[:4])
		} else if rd := strField(m, "streamStartDate"); len(rd) >= 4 {
			t.Year, _ = strconv.Atoi(rd[:4])
		}
	}
	return t
}

func parseAlbumMap(m map[string]any) model.Album {
	id := idField(m, "id")
	if id == "" {
		id = idField(m, "releaseId")
	}
	cover := strField(m, "cover")
	if cover == "" {
		cover = strField(m, "artwork")
	}
	numTracks := intField(m, "numberOfTracks")
	if numTracks == 0 {
		numTracks = intField(m, "trackCount")
	}
	relDate := strField(m, "releaseDate")
	if len(relDate) > 10 {
		relDate = relDate[:10]
	}
	a := model.Album{
		ID:          id,
		Title:       strField(m, "title"),
		CoverID:     cover,
		ReleaseDate: relDate,
		NumTracks:   numTracks,
		Quality:     strField(m, "audioQuality"),
	}
	a.Artist, a.ArtistID = extractArtist(m)
	if a.Artist == "" {
		if names, ok := m["artistNames"].([]any); ok && len(names) > 0 {
			if s, ok := names[0].(string); ok {
				a.Artist = s
			}
		}
	}
	return a
}

func parseArtistMap(m map[string]any) model.Artist {
	if sub, ok := m["artist"].(map[string]any); ok {
		m = sub
	}
	id := idField(m, "id")
	if id == "" {
		id = idField(m, "artistId")
	}
	name := strField(m, "name")
	if name == "" {
		name = strField(m, "displayName")
	}
	pic := strField(m, "picture")
	if pic == "" {
		pic = strField(m, "avatar")
	}
	return model.Artist{
		ID:        id,
		Name:      name,
		PictureID: pic,
	}
}

func extractArtist(m map[string]any) (name, id string) {
	if a, ok := m["artist"].(map[string]any); ok {
		return strField(a, "name"), idField(a, "id")
	}
	if list, ok := m["artists"].([]any); ok && len(list) > 0 {
		names := make([]string, 0, len(list))
		for _, elem := range list {
			if am, ok := elem.(map[string]any); ok {
				if n := strField(am, "name"); n != "" {
					names = append(names, n)
				}
				if id == "" {
					id = idField(am, "id")
				}
			}
		}
		return strings.Join(names, ", "), id
	}
	return "", ""
}

func strField(m map[string]any, key string) string {
	if v, ok := m[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func idField(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatInt(int64(x), 10)
	case json.Number:
		return x.String()
	default:
		return fmt.Sprint(x)
	}
}

func intField(m map[string]any, key string) int {
	v, ok := m[key]
	if !ok || v == nil {
		return 0
	}
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case string:
		n, _ := strconv.Atoi(x)
		return n
	default:
		return 0
	}
}
