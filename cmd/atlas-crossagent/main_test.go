package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
)

type countingCloser struct {
	mu     sync.Mutex
	closed int
}

func (c *countingCloser) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed++
	return nil
}

func (c *countingCloser) closeCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}

// TestBusStateConcurrentDropReplaceClose exercises the /ctl/bus-off,
// /ctl/bus-reset, and shutdown races under the race detector: every
// transition must be serialized, and no concurrent close/replacement may
// produce a data race or a double-close panic.
func TestBusStateConcurrentDropReplaceClose(t *testing.T) {
	state := &busState{}
	bus1 := &countingCloser{}
	rdb1 := &countingCloser{}
	state.replace(bus1, rdb1)

	var wg sync.WaitGroup
	for i := 0; i < 32; i++ {
		wg.Add(3)
		go func() {
			defer wg.Done()
			state.drop()
		}()
		go func() {
			defer wg.Done()
			state.replace(&countingCloser{}, &countingCloser{})
		}()
		go func() {
			defer wg.Done()
			state.close()
		}()
	}
	wg.Wait()
	state.close()
}

// TestCtlGuardGatesCtlSubtree pins the -ctl-token contract (AUDIT-P3-3): an
// empty token keeps the demo open, a set token rejects requests without (or
// with a wrong) bearer credential while letting the matching one through.
func TestCtlGuardGatesCtlSubtree(t *testing.T) {
	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	rr := httptest.NewRecorder()
	ctlGuard("", inner).ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/ctl/status", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("empty token must keep the demo open, got %d", rr.Code)
	}

	guarded := ctlGuard("s3cret", inner)
	for name, req := range map[string]*http.Request{
		"no token":         httptest.NewRequest(http.MethodPost, "/ctl/failpull", nil),
		"wrong token":      httptest.NewRequest(http.MethodPost, "/ctl/failpull", nil),
		"wrong scheme":     httptest.NewRequest(http.MethodPost, "/ctl/failpull", nil),
		"well-formed auth": httptest.NewRequest(http.MethodPost, "/ctl/status", nil),
	} {
		rr := httptest.NewRecorder()
		switch name {
		case "wrong token":
			req.Header.Set("Authorization", "Bearer nope")
		case "wrong scheme":
			req.Header.Set("Authorization", "Basic s3cret")
		case "well-formed auth":
			req.Header.Set("Authorization", "Bearer s3cret")
		}
		guarded.ServeHTTP(rr, req)
		want := http.StatusOK
		if name != "well-formed auth" {
			want = http.StatusUnauthorized
		}
		if rr.Code != want {
			t.Errorf("%s: got %d, want %d", name, rr.Code, want)
		}
	}
}

// TestCtlHandlersMountedOnGuardedMux pins the routing half of AUDIT-P3-3: a
// /ctl pattern registered on the outer mux would win ServeMux pattern
// specificity and bypass ctlGuard entirely, so every /ctl registration must
// sit on the guarded ctlMux (the first registration, failpull, was caught
// slipping past exactly this way).
func TestCtlHandlersMountedOnGuardedMux(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	for i, line := range strings.Split(string(src), "\n") {
		if strings.Contains(line, "mux.HandleFunc(\"") && strings.Contains(line, "/ctl/") {
			t.Fatalf("main.go:%d registers a /ctl route on the unguarded mux — move it to ctlMux or it bypasses -ctl-token:\n%s", i+1, line)
		}
	}
}
