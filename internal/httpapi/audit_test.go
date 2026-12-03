package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestAuditMiddlewarePassesFullBodyToHandler pins the AUDIT-P1-1 fix: the
// audit capture truncates only its own copy. A mutating payload larger than
// the per-entry maxBody (4096, the production default) must reach the
// handler intact — previously the truncated copy was re-injected as the
// request body, corrupting every admin write over 4KB with a misleading
// "invalid JSON body" 400.
func TestAuditMiddlewarePassesFullBodyToHandler(t *testing.T) {
	// ~9.8KB valid JSON, the shape of a real cross-server config publish.
	payload := []byte(`{"topology":{"clusters":[` + strings.Repeat(`{"id":"c","groups":[{"id":"g","servers":["s1","s2","s3"]}],`+`"match_domains":["m"],"crossplay_types":["t"]},`, 96) + `{"id":"last","groups":[]}]}}`)
	if !json.Valid(payload) {
		t.Fatal("test payload must be valid JSON")
	}
	if len(payload) <= 4096 {
		t.Fatalf("test payload = %d bytes, want > 4096", len(payload))
	}

	var handlerSaw int
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /v1/admin/crossserver/config", func(w http.ResponseWriter, r *http.Request) {
		buf := new(bytes.Buffer)
		if _, err := buf.ReadFrom(r.Body); err != nil {
			t.Errorf("handler body read: %v", err)
		}
		handlerSaw = buf.Len()
		if !json.Valid(buf.Bytes()) {
			t.Errorf("handler received invalid JSON (%d bytes)", buf.Len())
		}
		w.WriteHeader(http.StatusOK)
	})

	al := NewAuditLog(10, 4096, sinkLogger())
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("PUT", "/v1/admin/crossserver/config", bytes.NewReader(payload))
	al.Middleware(mux).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if handlerSaw != len(payload) {
		t.Fatalf("handler received %d bytes, want the full %d", handlerSaw, len(payload))
	}

	// The change record is still bounded by maxBody: a truncated copy, not
	// the full payload.
	entries := al.Recent(1)
	if len(entries) != 1 {
		t.Fatalf("audit entries = %d, want 1", len(entries))
	}
	if len(entries[0].Body) == 0 || len(entries[0].Body) >= len(payload) {
		t.Fatalf("audit body len = %d, want a truncated capture below %d", len(entries[0].Body), len(payload))
	}
}

// TestAuditMiddlewareRejectsOversizedBody: bodies beyond the overall
// request-body bound are rejected with an explicit 413 PAYLOAD_TOO_LARGE
// before the handler runs, and the rejection is still audited.
func TestAuditMiddlewareRejectsOversizedBody(t *testing.T) {
	payload := bytes.Repeat([]byte(`a`), maxRequestBody+1)

	handlerCalled := false
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /v1/admin/x", func(w http.ResponseWriter, _ *http.Request) {
		handlerCalled = true
		w.WriteHeader(http.StatusOK)
	})

	al := NewAuditLog(10, 4096, sinkLogger())
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("PUT", "/v1/admin/x", bytes.NewReader(payload))
	al.Middleware(mux).ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "PAYLOAD_TOO_LARGE") {
		t.Fatalf("body = %s, want PAYLOAD_TOO_LARGE", rec.Body.String())
	}
	if handlerCalled {
		t.Error("handler ran for an oversized body, want rejected before dispatch")
	}
	entries := al.Recent(1)
	if len(entries) != 1 || entries[0].Status != http.StatusRequestEntityTooLarge {
		t.Fatalf("audit entries = %+v, want one 413 entry", entries)
	}
}
