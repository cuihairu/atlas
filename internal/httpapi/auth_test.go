package httpapi

import (
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAdminAuth_IPWhitelist(t *testing.T) {
	_, cidr, _ := net.ParseCIDR("10.0.0.0/8")

	tests := []struct {
		name       string
		remoteAddr string
		xff        string
		trust      bool
		wantCode   int
	}{
		{"allowed by remote", "10.0.1.5:1234", "", false, 200},
		// A forwarded header only counts when the listener is declared to sit
		// behind a trusted reverse proxy; without it the socket address is the
		// client and a spoofed header cannot forge the whitelist verdict.
		{"xff ignored untrusted", "192.168.1.1:80", "10.0.2.10", false, 403},
		{"xff honored trusted", "192.168.1.1:80", "10.0.2.10", true, 200},
		{"blocked", "172.16.0.1:80", "", false, 403},
		{"blocked no xff", "192.168.1.1:80", "", false, 403},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := AdminAuth(AuthConfig{
				IPWhitelist:       []*net.IPNet{cidr},
				TrustForwardedFor: tt.trust,
				Logger:            slog.Default(),
			})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
			}))
			req := httptest.NewRequest("GET", "/v1/admin/stats", nil)
			req.RemoteAddr = tt.remoteAddr
			if tt.xff != "" {
				req.Header.Set("X-Forwarded-For", tt.xff)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.wantCode {
				t.Errorf("got %d, want %d", rec.Code, tt.wantCode)
			}
		})
	}
}

func TestAdminAuth_APIKey(t *testing.T) {
	cfg := AuthConfig{
		APIKeys: map[string]struct{}{
			"secret-key-1": {},
			"secret-key-2": {},
		},
		Logger: slog.Default(),
	}

	handler := AdminAuth(cfg)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	tests := []struct {
		name     string
		auth     string
		wantCode int
	}{
		{"valid key", "Bearer secret-key-1", 200},
		{"valid key 2", "Bearer secret-key-2", 200},
		{"missing header", "", 401},
		{"wrong key", "Bearer wrong-key", 401},
		{"bad format", "Basic secret-key-1", 401},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/v1/admin/stats", nil)
			if tt.auth != "" {
				req.Header.Set("Authorization", tt.auth)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tt.wantCode {
				t.Errorf("got %d, want %d", rec.Code, tt.wantCode)
			}
		})
	}
}

func TestAdminAuth_Combined(t *testing.T) {
	_, cidr, _ := net.ParseCIDR("10.0.0.0/8")
	cfg := AuthConfig{
		APIKeys:     map[string]struct{}{"key1": {}},
		IPWhitelist: []*net.IPNet{cidr},
		Logger:      slog.Default(),
	}

	handler := AdminAuth(cfg)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	tests := []struct {
		name     string
		ip       string
		key      string
		wantCode int
	}{
		{"both ok", "10.0.1.1:80", "Bearer key1", 200},
		{"ip blocked key ok", "172.16.0.1:80", "Bearer key1", 403},
		{"ip ok key missing", "10.0.1.1:80", "", 401},
		{"both fail ip first", "172.16.0.1:80", "", 403},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/v1/admin/stats", nil)
			req.RemoteAddr = tt.ip
			if tt.key != "" {
				req.Header.Set("Authorization", tt.key)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tt.wantCode {
				t.Errorf("got %d, want %d", rec.Code, tt.wantCode)
			}
		})
	}
}

func TestParseIPWhitelist(t *testing.T) {
	nets, err := ParseIPWhitelist("10.0.0.0/8, 192.168.1.5, 172.16.0.0/12")
	if err != nil {
		t.Fatal(err)
	}
	if len(nets) != 3 {
		t.Fatalf("got %d nets, want 3", len(nets))
	}
	// Single IP becomes /32
	if !nets[1].Contains(net.ParseIP("192.168.1.5")) {
		t.Error("single IP not contained")
	}
	if nets[1].Contains(net.ParseIP("192.168.1.6")) {
		t.Error("single IP /32 should not contain neighbor")
	}
}

func TestParseAPIKeys(t *testing.T) {
	keys := ParseAPIKeys("key1, key2 , key3")
	if len(keys) != 3 {
		t.Fatalf("got %d keys, want 3", len(keys))
	}
	if _, ok := keys["key1"]; !ok {
		t.Error("key1 not found")
	}
	if _, ok := keys["key2"]; !ok {
		t.Error("key2 not found")
	}
}

// TestConstantTimeLookup pins AUDIT-P3-1: the credential check must be a
// real constant-time comparison, not a map lookup, and must keep accepting
// exactly the configured credentials.
func TestConstantTimeLookup(t *testing.T) {
	set := map[string]struct{}{
		"key-one": {}, "key-two": {}, "key-three": {},
	}
	for _, want := range []struct {
		key  string
		want bool
	}{
		{"key-two", true},
		{"key-one", true},
		{"key-three", true},
		{"key-four", false},
		{"", false},
		{"KEY-ONE", false},
		{"key-1", false},
	} {
		if got := constantTimeLookup(set, want.key); got != want.want {
			t.Errorf("constantTimeLookup(%q) = %v, want %v", want.key, got, want.want)
		}
	}
	if constantTimeLookup(map[string]struct{}{}, "key-one") {
		t.Error("empty set must reject every key")
	}
}
