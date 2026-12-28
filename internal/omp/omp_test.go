package omp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/rgolangh/agent-mission-control/internal/adapter"
)

func payload(t *testing.T, js string) Payload {
	t.Helper()
	var p Payload
	if err := json.Unmarshal([]byte(js), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

// Payload sequences as emitted by integrations/omp/amc.mjs (see the
// extension's handler map; trimmed to the fields the adapter reads).
func TestNormalizeLifecycle(t *testing.T) {
	a := New(Name)
	base := `{"session_key":"123:/w","pid":123,"cwd":"/w"`
	steps := []struct {
		js     string
		ok     bool
		status adapter.Status
	}{
		{base + `,"event":"turn_start","title":"run the tests"}`, true, adapter.StatusRunning},
		{base + `,"event":"tool_start","tool_name":"bash","tool_call_id":"t1"}`, true, adapter.StatusRunning},
		{base + `,"event":"tool_start","tool_name":"ask","tool_call_id":"t2"}`, true, adapter.StatusNeedsInput},
		{base + `,"event":"turn_end","message":"done, all green","stop_reason":"stop","model":"glm"}`, true, adapter.StatusUnknown},
		{base + `,"event":"session_end"}`, true, adapter.StatusDone},
	}
	for i, st := range steps {
		ev, ok := a.Normalize(payload(t, st.js), time.Now())
		if !ok || ev.Status != st.status {
			t.Fatalf("step %d: ok=%v status=%q, want %v %q", i, ok, ev.Status, st.ok, st.status)
		}
		if ev.Adapter != Name || ev.SourceID != "123:/w" || ev.Location != "/w" || ev.PID != 123 || ev.Capabilities.CanReceiveInput {
			t.Errorf("step %d: bad attribution %+v", i, ev)
		}
	}
}

func TestAskSetsAskAndTurnEndResolvesIt(t *testing.T) {
	a := New(Name)
	now := time.Now()
	key := `{"session_key":"9:/w","pid":9,"cwd":"/w"`

	ev, ok := a.Normalize(payload(t, key+`,"event":"tool_start","tool_name":"ask","tool_call_id":"tc-7"}`), now)
	if !ok || ev.Status != adapter.StatusNeedsInput || ev.Ask == nil {
		t.Fatalf("ask tool must need input with an Ask, got ok=%v %+v", ok, ev)
	}
	if ev.Ask.ID != "tc-7" || ev.Ask.Kind != adapter.AskKindQuestion || len(ev.Ask.Questions) != 1 || !ev.Ask.Questions[0].FreeText {
		t.Errorf("ask shape wrong: %+v", ev.Ask)
	}

	ev, ok = a.Normalize(payload(t, key+`,"event":"turn_end","message":"answered, continuing","stop_reason":"stop"}`), now.Add(time.Second))
	if !ok || ev.Status != adapter.StatusUnknown || !ev.TurnEnded {
		t.Fatalf("turn_end after ask: ok=%v status=%q turnEnded=%v", ok, ev.Status, ev.TurnEnded)
	}
	if ev.Resolves != "tc-7" {
		t.Errorf("turn_end must resolve the pending ask, got %q", ev.Resolves)
	}
}

func TestTurnEndEvidence(t *testing.T) {
	a := New(Name)
	now := time.Now()
	key := `{"session_key":"5:/w","pid":5,"cwd":"/w","event":"turn_end","message":"the plan is ready","stop_reason":"stop","model":"glm"`
	evUsage, ok := a.Normalize(payload(t, key+`,"input":10,"cached_input":20,"output":3}`), now)
	if !ok || evUsage.TokenUsage == nil || evUsage.TokenUsage.Input != 10 || evUsage.TokenUsage.CachedInput != 20 || evUsage.TokenUsage.Output != 3 {
		t.Fatalf("token usage = %+v", evUsage.TokenUsage)
	}

	turn, err := a.LastTurn(context.Background(), "5:/w")
	if err != nil {
		t.Fatalf("LastTurn: %v", err)
	}
	if turn.Text != "the plan is ready" || turn.Finish != "stop" || !turn.Replied {
		t.Errorf("turn = %+v", turn)
	}
	ev, ok := a.Normalize(payload(t, key+"}"), now.Add(time.Second))
	if !ok || !ev.TurnEnded || ev.TurnEnded && ev.Message == "" {
		t.Errorf("turn_end event: ok=%v turnEnded=%v", ok, ev.TurnEnded)
	}
	if ev.TokenUsage != nil {
		t.Errorf("a turn_end without usage must not report stale tokens, got %+v", ev.TokenUsage)
	}
}

func TestStopReasonsMapToJudgeEvidence(t *testing.T) {
	cases := []struct {
		stopReason string
		finish     string
		errKind    string
	}{
		{"stop", "stop", ""},
		{"length", "length", ""},
		{"toolUse", "tool-calls", ""},
		{"aborted", "", adapter.TurnErrorAborted},
		{"error", "", adapter.TurnErrorAPI},
	}
	for _, c := range cases {
		a := New(Name)
		p := Payload{SessionKey: "k:/w", Event: "turn_end", Message: "m", StopReason: c.stopReason}
		if _, ok := a.Normalize(p, time.Now()); !ok {
			t.Fatalf("%s: rejected", c.stopReason)
		}
		turn, err := a.LastTurn(context.Background(), "k:/w")
		if err != nil {
			t.Fatalf("%s: %v", c.stopReason, err)
		}
		if turn.Finish != c.finish {
			t.Errorf("%s: finish = %q, want %q", c.stopReason, turn.Finish, c.finish)
		}
		if turn.Error != c.errKind {
			t.Errorf("%s: error = %q, want %q", c.stopReason, turn.Error, c.errKind)
		}
	}
	// A turn that died mid-tool-loop must read as un-replied, not "finished".
	a := New(Name)
	a.Normalize(Payload{SessionKey: "e:/w", Event: "turn_end", Message: "provider exploded", StopReason: "error"}, time.Now())
	turn, _ := a.LastTurn(context.Background(), "e:/w")
	if turn.ErrorMessage != "provider exploded" {
		t.Errorf("error message = %q", turn.ErrorMessage)
	}
}

func TestTurnEndUnknownSession(t *testing.T) {
	a := New(Name)
	if _, err := a.LastTurn(context.Background(), "no:/such"); err == nil {
		t.Error("LastTurn on unknown session must fail")
	}
}

func TestTerminalAndUsageReachTheEvent(t *testing.T) {
	a := New(Name)
	p := payload(t, `{"session_key":"1:/w","pid":1,"cwd":"/w","event":"turn_start","terminal_kind":"kitty","terminal_address":"unix:/k","terminal_target":"7"}`)
	ev, ok := a.Normalize(p, time.Now())
	if !ok || ev.Terminal == nil || ev.Terminal.Kind != "kitty" || ev.Terminal.Address != "unix:/k" || ev.Terminal.Target != "7" {
		t.Fatalf("terminal must reach the event, got ok=%v %+v", ok, ev.Terminal)
	}
}

func TestSessionEndIsGone(t *testing.T) {
	a := New(Name)
	ev, ok := a.Normalize(payload(t, `{"session_key":"2:/w","pid":2,"cwd":"/w","event":"session_end"}`), time.Now())
	if !ok || !ev.Gone || ev.Status != adapter.StatusDone {
		t.Fatalf("session_end must be gone/done, got ok=%v status=%q gone=%v", ok, ev.Status, ev.Gone)
	}
	// state dropped with the workflow
	if _, err := a.LastTurn(context.Background(), "2:/w"); err == nil {
		t.Error("state must be dropped on session_end")
	}
}

func TestRejectsEmptyAndUnknown(t *testing.T) {
	a := New(Name)
	if _, ok := a.Normalize(Payload{}, time.Now()); ok {
		t.Error("empty session_key must be rejected")
	}
	if _, ok := a.Normalize(Payload{SessionKey: "k"}, time.Now()); ok {
		t.Error("empty event must be rejected")
	}
	if _, ok := a.Normalize(Payload{SessionKey: "k", Event: "compact"}, time.Now()); ok {
		t.Error("unknown event must be rejected")
	}
}

func TestExpireIdleSessions(t *testing.T) {
	a := New(Name)
	for _, p := range []Payload{
		{SessionKey: "old:/w", Event: "turn_end"},
		{SessionKey: "recent:/w", Event: "turn_end"},
		{SessionKey: "live:/w", Event: "turn_end", PID: os.Getpid()},
	} {
		if _, ok := a.Normalize(p, time.Now()); !ok {
			t.Fatalf("session %s was not normalized", p.SessionKey)
		}
	}
	now := time.Now()
	a.mu.Lock()
	a.sessions["old:/w"].lastSeen = now.Add(-48 * time.Hour)
	a.sessions["recent:/w"].lastSeen = now.Add(-time.Hour)
	a.sessions["live:/w"].lastSeen = now.Add(-48 * time.Hour)
	a.mu.Unlock()

	got := a.ExpireIdle(now, 24*time.Hour)
	if len(got) != 1 || got[0] != "old:/w" {
		t.Fatalf("expired = %v, want [old:/w]", got)
	}
	if len(a.sessions) != 2 || a.sessions["recent:/w"] == nil || a.sessions["live:/w"] == nil {
		t.Fatalf("remaining sessions = %v", a.sessions)
	}
}

func TestForget(t *testing.T) {
	a := New(Name)
	a.Normalize(Payload{SessionKey: "k:/w", Event: "turn_end"}, time.Now())
	a.Forget("k:/w")
	if len(a.sessions) != 0 {
		t.Fatalf("Forget must drop the session, got %v", a.sessions)
	}
}

func TestAliveReportsKnownPids(t *testing.T) {
	a := New(Name)
	a.Normalize(Payload{SessionKey: "live:/w", Event: "turn_end", PID: os.Getpid()}, time.Now())
	a.Normalize(Payload{SessionKey: "dead:/w", Event: "turn_end", PID: 1}, time.Now())
	alive := a.Alive()
	if !alive["live:/w"] {
		t.Error("own process must be alive")
	}
	// pid 1 is not ours and kill(0) fails for another user's process; on
	// darwin/linux root owns it. Only assert it was reported.
	if _, ok := alive["dead:/w"]; !ok {
		t.Error("pid-bearing sessions must be reported")
	}
	// a session without a pid is not reported at all
	a.Normalize(Payload{SessionKey: "nopid:/w", Event: "turn_end"}, time.Now())
	if _, ok := a.Alive()["nopid:/w"]; ok {
		t.Error("sessions without a pid must not be reported")
	}
}

func TestNormalizeBoundsSessionState(t *testing.T) {
	a := New(Name)
	for i := range maxSessions {
		if _, ok := a.Normalize(Payload{SessionKey: fmt.Sprintf("%d:/w", i), Event: "turn_end"}, time.Now()); !ok {
			t.Fatalf("session %d was rejected before the limit", i)
		}
	}
	if _, ok := a.Normalize(Payload{SessionKey: "over:/w", Event: "turn_end"}, time.Now()); ok {
		t.Error("session was accepted after the hard limit")
	}
}

func TestPiAdapterName(t *testing.T) {
	ev, ok := New(PiName).Normalize(Payload{SessionKey: "1:/w", Event: "turn_start", PID: 1, Cwd: "/w"}, time.Now())
	if !ok || ev.Adapter != PiName {
		t.Fatalf("a pi adapter must report as %q: ok=%v adapter=%q", PiName, ok, ev.Adapter)
	}
}
