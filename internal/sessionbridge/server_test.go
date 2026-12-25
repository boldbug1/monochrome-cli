package sessionbridge

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

func TestSessionBridgeLifecycleAndGuards(t *testing.T) {
	var got SessionUpdate
	srv := New("127.0.0.1:0", func(u SessionUpdate) {
		got = u
	}, func() (bool, int64) {
		return got.Session != "", got.Expires
	})
	if err := srv.Start(); err != nil {
		t.Fatalf("start bridge: %v", err)
	}
	defer func() { _ = srv.Close() }()

	base := "http://" + srv.Addr()

	// Reject random web page Origin (CSRF guard).
	req, _ := http.NewRequest(http.MethodPost, base+"/session", bytes.NewBufferString(`{"session":"bad","expires":1}`))
	req.Header.Set("Origin", "https://evil.example.com")
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("evil post: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for web origin, got %d", resp.StatusCode)
	}

	// Reject non-loopback Host header (DNS rebinding guard).
	reqHost, _ := http.NewRequest(http.MethodGet, base+"/health", nil)
	reqHost.Host = "evil.example.com:47832"
	respHost, err := http.DefaultClient.Do(reqHost)
	if err != nil {
		t.Fatalf("rebinding get: %v", err)
	}
	_ = respHost.Body.Close()
	if respHost.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for foreign host, got %d", respHost.StatusCode)
	}

	// Accept valid extension Origin POST.
	reqOK, _ := http.NewRequest(http.MethodPost, base+"/session", bytes.NewBufferString(`{"session":"tok_ok_123","expires":1893456000}`))
	reqOK.Header.Set("Origin", "chrome-extension://abcdefghijklmnop")
	reqOK.Header.Set("Content-Type", "application/json")
	respOK, err := http.DefaultClient.Do(reqOK)
	if err != nil {
		t.Fatalf("valid post: %v", err)
	}
	_ = respOK.Body.Close()
	if respOK.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 for extension POST, got %d", respOK.StatusCode)
	}
	if got.Session != "tok_ok_123" || got.Expires != 1893456000 {
		t.Fatalf("unexpected update: %+v", got)
	}

	// Verify /health reflects synced session.
	respH, err := http.Get(base + "/health")
	if err != nil {
		t.Fatalf("health get: %v", err)
	}
	defer respH.Body.Close()
	var health struct {
		OK         bool  `json:"ok"`
		HasSession bool  `json:"has_session"`
		Expires    int64 `json:"expires"`
	}
	if err := json.NewDecoder(respH.Body).Decode(&health); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if !health.OK || !health.HasSession || health.Expires != 1893456000 {
		t.Fatalf("unexpected health payload: %+v", health)
	}
}
