package api

import (
	"encoding/json"
	"net/url"
	"strings"
)

// ParseSessionInput accepts a raw session token, a full stream URL containing ?s=...,
// or the raw localStorage JSON {"session":"...","expires":1234567890}.
func ParseSessionInput(raw string) (token string, expires int64) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", 0
	}

	// JSON object from localStorage.getItem('playback-session').
	if strings.HasPrefix(s, "{") {
		var obj struct {
			Session string `json:"session"`
			Expires int64  `json:"expires"`
		}
		if err := json.Unmarshal([]byte(s), &obj); err == nil && strings.TrimSpace(obj.Session) != "" {
			return strings.TrimSpace(obj.Session), obj.Expires
		}
	}

	// Full URL containing ?s=<token>.
	if strings.Contains(s, "://") || strings.Contains(s, "s=") {
		if u, err := url.Parse(s); err == nil {
			if tok := strings.TrimSpace(u.Query().Get("s")); tok != "" {
				return tok, 0
			}
		}
		if idx := strings.Index(s, "s="); idx >= 0 {
			rest := s[idx+2:]
			if amp := strings.IndexByte(rest, '&'); amp >= 0 {
				rest = rest[:amp]
			}
			if decoded, err := url.QueryUnescape(rest); err == nil && strings.TrimSpace(decoded) != "" {
				return strings.TrimSpace(decoded), 0
			}
		}
	}

	// Plain raw token (strip optional surrounding quotes).
	s = strings.Trim(s, `"'`)
	return strings.TrimSpace(s), 0
}
