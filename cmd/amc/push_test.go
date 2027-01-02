package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/rgolangh/agent-mission-control/internal/adapter"
	"github.com/rgolangh/agent-mission-control/internal/claudecode"
	"github.com/rgolangh/agent-mission-control/internal/daemon"
	"github.com/rgolangh/agent-mission-control/internal/omp"
)

func testServer() *server {
	return &server{ctx: context.Background(), store: daemon.NewStore(), logf: func(string, ...any) {}}
}

// pushAgentNamed returns the agent serve wires under name.
func pushAgentNamed(t *testing.T, s *server, name string) pushAgent {
	t.Helper()
	for _, a := range s.pushAgents() {
		if a.name == name {
			return a
		}
	}
	t.Fatalf("no push agent %q", name)
	return pushAgent{}
}

func ompServe(t *testing.T) (*daemon.Store, *httptest.Server) {
	t.Helper()
	s := testServer()
	h := daemon.Guard(pushAgentNamed(t, s, omp.Name).hooks)
	srv := httptest.NewServer(h) // 127.0.0.1: the loopback guard passes
	t.Cleanup(srv.Close)
	return s.store, srv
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

// The sweep drops a workflow whose agent process is gone: closing a
// terminal sends no session end.
func TestSweepDropsExitedProcess(t *testing.T) {
	s := testServer()
	a := pushAgentNamed(t, s, omp.Name)
	srv := httptest.NewServer(daemon.Guard(a.hooks))
	defer srv.Close()
	const gone = 2_000_000_000 // no such pid
	postOMP(t, srv.URL, `{"session_key":"9:/w","pid":2000000000,"cwd":"/w","event":"turn_start"}`)
	if _, ok := s.store.Get("omp:9:/w"); !ok {
		t.Fatal("turn_start must create the workflow")
	}
	s.sweep([]pushAgent{a}, 0, time.Now())
	if _, ok := s.store.Get("omp:9:/w"); ok {
		t.Fatalf("pid %d is not running: the sweep must drop its workflow", gone)
	}
	if alive := a.tracker.Alive(); len(alive) != 0 {
		t.Errorf("the adapter must forget the session too, still has %v", alive)
	}
}

func TestPushAgentRoutes(t *testing.T) {
	var names []string
	for _, a := range testServer().pushAgents() {
		names = append(names, a.name)
	}
	if got := strings.Join(names, ","); got != "claude-code,omp,pi" {
		t.Errorf("push agents = %s; their names are the /hooks/<name> routes the plugins POST to", got)
	}
}

// Issue 35: the verdict of a claude -p worker outlives its process.
func TestHeadlessVerdictSurvivesExit(t *testing.T) {
	s := testServer()
	a := pushAgentNamed(t, s, claudecode.Name)
	srv := httptest.NewServer(daemon.Guard(a.hooks))
	defer srv.Close()
	base := `{"session_id":"w1","cwd":"/w","mc_headless":true,"mc_agent_pid":2000000000,`
	for _, js := range []string{
		`"hook_event_name":"UserPromptSubmit","prompt":"run the tests"}`,
		`"hook_event_name":"PermissionRequest","tool_name":"Bash"}`,
	} {
		postOMP(t, srv.URL, base+js)
	}
	if w, _ := s.store.Get("claude-code:w1"); w.Status != adapter.StatusRunning {
		t.Fatalf("issue 36: an unanswerable request showed as %q", w.Status)
	}
	s.sweep([]pushAgent{a}, time.Hour, time.Now())
	w, ok := s.store.Get("claude-code:w1")
	if !ok || w.Status != adapter.StatusStuck || !w.Ended || !w.Headless {
		t.Fatalf("killed worker = %+v ok=%v", w, ok)
	}
	s.sweep([]pushAgent{a}, time.Hour, time.Now().Add(2*time.Hour))
	if _, ok := s.store.Get("claude-code:w1"); ok {
		t.Error("an ended workflow must expire, even a stuck one")
	}
}
