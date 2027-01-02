package daemon

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rgolangh/agent-mission-control/internal/adapter"
	"github.com/rgolangh/agent-mission-control/internal/procs"
)

const deadPID = 2_000_000_000

// restart saves s and returns a fresh store restored from the file.
func restart(t *testing.T, s *Store, path string) *Store {
	t.Helper()
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	n := NewStore()
	if _, err := n.Restore(path, time.Now()); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestStateSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "state.json")
	s, t0 := NewStore(), time.Now().Add(-time.Hour)
	e := ev("fin", adapter.StatusRunning, "working", t0)
	e.Title, e.Location = "Fix the parser", "/w"
	s.Apply(e)
	e = ev("fin", adapter.StatusDone, "all tests pass", t0.Add(time.Minute))
	e.Rule = "finished"
	s.Apply(e)
	ask := ev("ask", adapter.StatusNeedsInput, "asked: which DB?", t0)
	a := question("q1", false, true, "x")
	ask.Ask, ask.Capabilities.CanReceiveInput = a, true
	live(s, ask, "origin-1")

	n := restart(t, s, path)
	w, ok := n.Get("opencode:fin")
	if !ok || w.Status != adapter.StatusDone || w.Message != "all tests pass" || w.Title != "Fix the parser" || w.Location != "/w" || w.Stale {
		t.Fatalf("finished workflow = %+v ok=%v", w, ok)
	}
	if !w.UpdatedAt.Equal(t0.Add(time.Minute)) || len(w.History) != 2 || w.History[1].Rule != "finished" {
		t.Errorf("times or history lost: %+v", w)
	}

	// A waiting workflow is a claim about now that nobody has checked.
	w, _ = n.Get("opencode:ask")
	if w.Status != adapter.StatusNeedsInput || !w.Stale || len(w.Pending) != 0 || w.Capabilities.CanReceiveInput {
		t.Errorf("waiting workflow must come back stale and without its ask: %+v", w)
	}
	if _, err := n.Answer(context.Background(), "opencode:ask", AnswerRequest{Choice: "x"}); !errors.Is(err, ErrCannotReceive) {
		t.Errorf("answering unconfirmed state: %v", err)
	}
	// Its source reports again: current, and answerable.
	live(n, ask, "origin-1")
	if w, _ = n.Get("opencode:ask"); w.Stale || len(w.Pending) != 1 {
		t.Errorf("a live event must confirm it: %+v", w)
	}
}

// The source reconnects and does not mention a workflow that was running.
func TestRestoredWorkflowIsReconciled(t *testing.T) {
	s := NewStore()
	live(s, ev("a", adapter.StatusRunning, "working", time.Now()), "origin-1")
	n := restart(t, s, filepath.Join(t.TempDir(), "state.json"))
	n.BeginSync("origin-1")
	n.EndSync("origin-1", time.Now())
	if w, _ := n.Get("opencode:a"); w.Status != adapter.StatusDone || w.Stale {
		t.Errorf("after the sync: %+v", w)
	}
}

func TestStateFileIsPrivateAndMinimal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "d", "state.json")
	s, t0 := NewStore(), time.Now()
	s.Apply(ev("a", adapter.StatusRunning, "EARLIER-TEXT", t0))
	e := ev("a", adapter.StatusNeedsInput, "asked", t0.Add(time.Second))
	a := question("q1", false, true, "OPTION-TEXT")
	e.Ask = a
	s.Apply(e)
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]os.FileMode{path: 0o600, filepath.Dir(path): 0o700} {
		if st, err := os.Stat(p); err != nil || st.Mode().Perm() != want {
			t.Errorf("%s: mode %v err %v, want %v", p, st.Mode().Perm(), err, want)
		}
	}
	b, _ := os.ReadFile(path)
	for _, secret := range []string{"EARLIER-TEXT", "OPTION-TEXT"} {
		if strings.Contains(string(b), secret) {
			t.Errorf("%s was written to disk", secret)
		}
	}

	// Unchanged state is not rewritten.
	os.Remove(path)
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("unchanged state was written again")
	}
}

func TestRestoreSetsAsideUnusableFiles(t *testing.T) {
	for name, body := range map[string]string{
		"cut short":     `{"version":1,"workflows":[{"id":"open`,
		"newer version": `{"version":99,"workflows":[]}`,
	} {
		path := filepath.Join(t.TempDir(), "state.json")
		os.WriteFile(path, []byte(body), 0o600)
		s := NewStore()
		if n, err := s.Restore(path, time.Now()); err == nil || n != 0 {
			t.Errorf("%s: n=%d err=%v", name, n, err)
		}
		if b, err := os.ReadFile(path + ".bad"); err != nil || string(b) != body {
			t.Errorf("%s: not kept for inspection: %v", name, err)
		}
	}
	if n, err := NewStore().Restore(filepath.Join(t.TempDir(), "none"), time.Now()); n != 0 || err != nil {
		t.Errorf("first start: n=%d err=%v", n, err)
	}
}

func TestRestoreDropsWorkflowsOfExitedProcesses(t *testing.T) {
	s, now := NewStore(), time.Now()
	for id, pid := range map[string]int{"gone": deadPID, "alive": os.Getpid()} {
		e := ev(id, adapter.StatusDone, "done", now)
		e.PID = pid
		s.Apply(e)
	}
	worker := ev("worker", adapter.StatusRunning, "working", now)
	worker.PID, worker.Headless = deadPID, true
	s.Apply(worker)

	n := restart(t, s, filepath.Join(t.TempDir(), "state.json"))
	if _, ok := n.Get("opencode:gone"); ok {
		t.Error("its terminal closed while the daemon was down: it must go")
	}
	if w, ok := n.Get("opencode:alive"); !ok || len(w.PIDs) == 0 {
		t.Errorf("a live process's workflow must stay, with its window: %+v", w)
	}
	if w, ok := n.Get("opencode:worker"); !ok || w.Status != adapter.StatusStuck || !w.Ended || w.Stale {
		t.Errorf("a headless worker that died unseen = %+v ok=%v", w, ok)
	}
}

// The same pid, but another process: after a reboot, numbers start over.
func TestRestoredPIDMustBeTheSameProcess(t *testing.T) {
	start := procs.StartTime(os.Getpid())
	if start == 0 {
		t.Skip("no process start times on this platform")
	}
	if !sameProcess(os.Getpid(), start) || sameProcess(os.Getpid(), start+1) {
		t.Error("a pid must match its start time too")
	}
}

func TestUnconfirmedAndEndedWorkflowsExpire(t *testing.T) {
	s, old := NewStore(), time.Now().Add(-20*time.Hour)
	s.Apply(ev("waiting", adapter.StatusNeedsInput, "asked", old))
	n := restart(t, s, filepath.Join(t.TempDir(), "state.json"))
	if got := n.PruneIdle("", time.Now(), 10*time.Hour); len(got) != 1 {
		t.Errorf("a restored workflow whose source never returned must expire, pruned %v", got)
	}

	s = NewStore()
	s.Apply(ev("stuck", adapter.StatusStuck, "blocked", old))
	e := ev("worker", adapter.StatusStuck, "blocked", old)
	e.Ended = true
	s.Apply(e)
	if got := s.PruneIdle("", time.Now(), 10*time.Hour); len(got) != 1 || got[0] != "opencode:worker" {
		t.Errorf("only the ended one may expire, pruned %v", got)
	}
}

func TestEndedKeepsVerdictUntilTheSourceReturns(t *testing.T) {
	s, t0 := NewStore(), time.Now()
	e := ev("a", adapter.StatusStuck, "blocked: go test", t0)
	e.PID = os.Getpid()
	s.Apply(e)
	end := ev("a", "", "", t0.Add(time.Second))
	end.Ended, end.PID = true, os.Getpid()
	if !s.Apply(end) {
		t.Error("ending is a change")
	}
	w, _ := s.Get("opencode:a")
	if w.Status != adapter.StatusStuck || w.Message != "blocked: go test" || !w.Ended || len(w.PIDs) != 0 {
		t.Errorf("ended = %+v", w)
	}
	s.Apply(ev("a", adapter.StatusRunning, "working", t0.Add(time.Minute)))
	if w, _ = s.Get("opencode:a"); w.Ended {
		t.Error("a resumed session is not over")
	}
}
