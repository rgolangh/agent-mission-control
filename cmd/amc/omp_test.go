package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rgolangh/agent-mission-control/internal/adapter"
	"github.com/rgolangh/agent-mission-control/internal/daemon"
	"github.com/rgolangh/agent-mission-control/internal/omp"
)

func ompServe(t *testing.T) (*daemon.Store, *httptest.Server) {
	t.Helper()
	store := daemon.NewStore()
	h := daemon.Guard(ompHooks(context.Background(), store, omp.New(), func(string, ...any) {}, false))
	srv := httptest.NewServer(h) // 127.0.0.1: the loopback guard passes
	t.Cleanup(srv.Close)
	return store, srv
}

func postOMP(t *testing.T, url, body string) *http.Response {
	t.Helper()
	resp, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp
}

func TestOmpHooksLifecycle(t *testing.T) {
	store, srv := ompServe(t)
	base := `{"session_key":"123:/w","pid":123,"cwd":"/w"`

	if resp := postOMP(t, srv.URL, base+`,"event":"turn_start","title":"run the tests"}`); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("turn_start: status %d", resp.StatusCode)
	}
	w, ok := store.Get("omp:123:/w")
	if !ok || w.Status != adapter.StatusRunning || w.Title != "run the tests" || w.Location != "/w" {
		t.Fatalf("workflow = %+v ok=%v", w, ok)
	}
	if w.Capabilities.CanReceiveInput {
		t.Error("omp is read-only; CanReceiveInput must be false")
	}

	postOMP(t, srv.URL, base+`,"event":"tool_start","tool_name":"ask","tool_call_id":"t1"}`)
	w, _ = store.Get("omp:123:/w")
	if w.Status != adapter.StatusNeedsInput || len(w.Pending) != 1 {
		t.Fatalf("after ask: status=%q pending=%d", w.Status, len(w.Pending))
	}

	postOMP(t, srv.URL, base+`,"event":"turn_end","message":"all green","stop_reason":"stop"}`)
	w, _ = store.Get("omp:123:/w")
	if w.Status == adapter.StatusNeedsInput || len(w.Pending) != 0 {
		t.Fatalf("turn_end must clear the ask: status=%q pending=%d", w.Status, len(w.Pending))
	}

	postOMP(t, srv.URL, base+`,"event":"session_end"}`)
	if _, ok := store.Get("omp:123:/w"); ok {
		t.Fatal("session_end must drop the workflow")
	}
}

func TestOmpHooksBadInput(t *testing.T) {
	store, srv := ompServe(t)

	resp, err := http.Post(srv.URL, "text/plain", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Errorf("wrong content type: status %d, want 415", resp.StatusCode)
	}

	if resp := postOMP(t, srv.URL, `{not json`); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("bad json: status %d, want 400", resp.StatusCode)
	}
	// Structurally valid but session-less: answered 204 (like the claude
	// endpoint) and ignored, no state.
	if resp := postOMP(t, srv.URL, `{"session_key":"","event":"turn_start"}`); resp.StatusCode != http.StatusNoContent {
		t.Errorf("missing session_key: status %d, want 204", resp.StatusCode)
	}

	// >1 MiB body must be rejected, not buffered fully or panicked on.
	big := `{"session_key":"1:/w","event":"turn_end","message":"` + strings.Repeat("x", 2<<20) + `"}`
	if resp := postOMP(t, srv.URL, big); resp.StatusCode != http.StatusBadRequest {
		t.Errorf("oversized body: status %d, want 400", resp.StatusCode)
	}

	if _, ok := store.Get("omp:1:/w"); ok {
		t.Error("rejected payloads must leave no workflow behind")
	}
}

func TestOmpIdleAfterConst(t *testing.T) {
	if ompIdleAfter != 24*time.Hour {
		t.Errorf("ompIdleAfter = %s, want 24h", ompIdleAfter)
	}
}
