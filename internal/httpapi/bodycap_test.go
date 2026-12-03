package httpapi

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestBodyCapRejectsOversizedBody pins the AUDIT-P2-3 fix: a body beyond the
// cap is rejected with an explicit 413 PAYLOAD_TOO_LARGE before the handler
// runs, instead of being buffered whole into memory.
func TestBodyCapRejectsOversizedBody(t *testing.T) {
	handlerCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		handlerCalled = true
		w.WriteHeader(http.StatusOK)
	})
	mw := BodyCapMiddleware(64)(next)

	req := httptest.NewRequest("POST", "/v1/registry/servers/register", bytes.NewReader(bytes.Repeat([]byte(`a`), 65)))
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "PAYLOAD_TOO_LARGE") {
		t.Fatalf("body = %s, want PAYLOAD_TOO_LARGE", rec.Body.String())
	}
	if handlerCalled {
		t.Error("handler ran for an oversized body, want rejected before dispatch")
	}
}

// TestBodyCapPassesIntactBodyUnderTheCap: a legitimate body at exactly the
// limit reaches the handler whole — the cap never truncates, it only bounds
// what it is willing to buffer.
func TestBodyCapPassesIntactBodyUnderTheCap(t *testing.T) {
	payload := bytes.Repeat([]byte(`{"id":`), 10) // 60 bytes
	var saw []byte
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := new(bytes.Buffer)
		_, _ = buf.ReadFrom(r.Body)
		saw = buf.Bytes()
		w.WriteHeader(http.StatusOK)
	})
	mw := BodyCapMiddleware(len(payload))(next)

	req := httptest.NewRequest("POST", "/v1/registry/servers/register", bytes.NewReader(payload))
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !bytes.Equal(saw, payload) {
		t.Fatalf("handler body = %d bytes, want the full %d", len(saw), len(payload))
	}
}

// TestBodyCapDisabledWithZeroLimit: limit 0 keeps the legacy unbounded
// behavior for callers that opt out.
func TestBodyCapDisabledWithZeroLimit(t *testing.T) {
	handlerCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		handlerCalled = true
		w.WriteHeader(http.StatusOK)
	})
	mw := BodyCapMiddleware(0)(next)

	req := httptest.NewRequest("POST", "/v1/x", bytes.NewReader(bytes.Repeat([]byte(`a`), 4096)))
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK || !handlerCalled {
		t.Fatalf("status = %d called=%v, want 200 with the cap disabled", rec.Code, handlerCalled)
	}
}
