package api

import (
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"strings"
)

// StreamSource represents a resolved playable stream URL or temp DASH manifest.
type StreamSource struct {
	URL              string
	MimeType         string
	Codec            string
	IsDASH           bool
	TempManifestPath string
}

// Cleanup removes any temporary manifest file created for DASH playback.
func (s *StreamSource) Cleanup() {
	if s != nil && s.TempManifestPath != "" {
		_ = os.Remove(s.TempManifestPath)
		s.TempManifestPath = ""
	}
}

type jsonManifest struct {
	MimeType string   `json:"mimeType"`
	Codecs   string   `json:"codecs"`
	URLs     []string `json:"urls"`
}

// DecodeManifest decodes a base64-encoded Tidal/HiFi manifest (JSON BTS or DASH XML).
func DecodeManifest(manifestMimeType, b64Manifest string) (*StreamSource, error) {
	b64Manifest = strings.TrimSpace(b64Manifest)
	if b64Manifest == "" {
		return nil, errors.New("empty stream manifest")
	}

	raw, err := decodeBase64Flexible(b64Manifest)
	if err != nil {
		return nil, fmt.Errorf("decode base64 manifest: %w", err)
	}

	trimmed := strings.TrimSpace(string(raw))
	lowerMime := strings.ToLower(manifestMimeType)

	// JSON BTS manifest (direct URL list)
	if strings.Contains(lowerMime, "json") || strings.Contains(lowerMime, "tidal.bts") || strings.HasPrefix(trimmed, "{") {
		var jm jsonManifest
		if err := json.Unmarshal(raw, &jm); err != nil {
			return nil, fmt.Errorf("parse JSON manifest: %w", err)
		}
		if len(jm.URLs) == 0 || strings.TrimSpace(jm.URLs[0]) == "" {
			return nil, errors.New("JSON manifest contains no stream URLs")
		}
		return &StreamSource{
			URL:      jm.URLs[0],
			MimeType: jm.MimeType,
			Codec:    jm.Codecs,
			IsDASH:   false,
		}, nil
	}

	// DASH XML manifest
	if strings.Contains(lowerMime, "dash+xml") || strings.HasPrefix(trimmed, "<") {
		if baseURL, codec := extractSimpleDASHURL(raw); baseURL != "" && !strings.Contains(trimmed, "SegmentTemplate") {
			return &StreamSource{
				URL:      baseURL,
				MimeType: "application/dash+xml",
				Codec:    codec,
				IsDASH:   false,
			}, nil
		}
		tmp, err := os.CreateTemp("", "monochrome-dash-*.mpd")
		if err != nil {
			return nil, fmt.Errorf("create temp DASH manifest: %w", err)
		}
		if _, err := tmp.Write(raw); err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
			return nil, fmt.Errorf("write temp DASH manifest: %w", err)
		}
		if err := tmp.Close(); err != nil {
			_ = os.Remove(tmp.Name())
			return nil, fmt.Errorf("close temp DASH manifest: %w", err)
		}
		_, codec := extractSimpleDASHURL(raw)
		return &StreamSource{
			URL:              tmp.Name(),
			MimeType:         "application/dash+xml",
			Codec:            codec,
			IsDASH:           true,
			TempManifestPath: tmp.Name(),
		}, nil
	}

	return nil, fmt.Errorf("unsupported manifest type: %q", manifestMimeType)
}

func decodeBase64Flexible(s string) ([]byte, error) {
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	if b, err := base64.RawStdEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	if b, err := base64.URLEncoding.DecodeString(s); err == nil {
		return b, nil
	}
	return base64.RawURLEncoding.DecodeString(s)
}

func extractSimpleDASHURL(raw []byte) (baseURL string, codec string) {
	type representation struct {
		Codecs  string `xml:"codecs,attr"`
		BaseURL string `xml:"BaseURL"`
	}
	type adaptationSet struct {
		Representations []representation `xml:"Representation"`
	}
	type period struct {
		AdaptationSets []adaptationSet `xml:"AdaptationSet"`
	}
	type mpd struct {
		Periods []period `xml:"Period"`
	}

	var doc mpd
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return "", ""
	}
	for _, p := range doc.Periods {
		for _, a := range p.AdaptationSets {
			for _, r := range a.Representations {
				if r.Codecs != "" && codec == "" {
					codec = r.Codecs
				}
				if u := strings.TrimSpace(r.BaseURL); u != "" && baseURL == "" {
					baseURL = u
				}
			}
		}
	}
	return baseURL, codec
}
