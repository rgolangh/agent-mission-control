package claudecode

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/rgolangh/agent-mission-control/internal/adapter"
)

// headlessHook passes a payload through Minimize, as amc hook does.
func headlessHook(t *testing.T, js string) Hook {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(js), &m); err != nil {
		t.Fatal(err)
	}
	m["mc_headless"] = true
	b, _ := json.Marshal(Minimize(m))
	return hook(t, string(b))
}

// The hooks of a claude -p whose command was not allowed, as captured from
// Claude Code 2.1.358 (trimmed).
func TestHeadlessRun(t *testing.T) {
	a, now := New(), time.Now()
	base := `{"session_id":"w1","cwd":"/w","permission_mode":"default",`
	for _, h := range []struct {
		js     string
		ok     bool
		status adapter.Status
	}{
		{base + `"hook_event_name":"UserPromptSubmit","prompt":"touch a file"}`, true, adapter.StatusRunning},
		{base + `"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"touch hello.txt"}}`, true, adapter.StatusRunning},
		{base + `"hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"touch hello.txt"}}`, false, ""},
		{base + `"hook_event_name":"Notification","notification_type":"permission_prompt","message":"Claude needs your permission"}`, false, ""},
		{base + `"hook_event_name":"PreToolUse","tool_name":"AskUserQuestion","tool_use_id":"t","tool_input":{"questions":[{"question":"Which?"}]}}`, false, ""},
		{base + `"hook_event_name":"Stop","last_assistant_message":"I could not create hello.txt."}`, true, adapter.StatusDone},
	} {
		ev, ok := a.Normalize(headlessHook(t, h.js), now)
		if ok != h.ok || ev.Status != h.status || ev.Ask != nil {
			t.Errorf("%s\n got ok=%v %q ask=%v, want %v %q", h.js, ok, ev.Status, ev.Ask, h.ok, h.status)
		}
	}
	ev, ok := a.Normalize(headlessHook(t, base+`"hook_event_name":"SessionEnd","reason":"other"}`), now)
	if !ok || ev.Gone || !ev.Ended || ev.Status != "" {
		t.Errorf("the verdict from Stop must stand when it exits: %+v", ev)
	}
	if len(a.sessions) != 0 {
		t.Error("a finished session must not be kept")
	}
}

// The same request in a terminal is one you can answer.
func TestAttendedPermissionStillNeedsYou(t *testing.T) {
	a := New()
	ev, ok := a.Normalize(hook(t, `{"session_id":"s","hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"ls"}}`), time.Now())
	if !ok || ev.Status != adapter.StatusNeedsInput {
		t.Errorf("got ok=%v %q", ok, ev.Status)
	}
}

func TestHeadlessCutShortIsJudgedFromTheTranscript(t *testing.T) {
	tp := writeTranscript(t, prompt, toolUse)
	a := New()
	a.ProjectsDirs = []string{filepath.Dir(tp)}
	a.Normalize(headlessHook(t, `{"session_id":"w","transcript_path":"`+tp+`","hook_event_name":"UserPromptSubmit","prompt":"x","mc_agent_pid":2000000000}`), time.Now())
	if alive, known := a.Alive()["w"]; !known || alive {
		t.Fatal("the process is gone")
	}
	ev := a.Exited("w", time.Now()) // killed: no Stop, no SessionEnd
	if ev.Gone || !ev.Ended || !ev.TurnEnded || ev.Status != adapter.StatusStuck {
		t.Errorf("killed headless run = %+v", ev)
	}
	if turn, err := a.LastTurn(context.Background(), "w"); err != nil || turn.Finish != "tool-calls" {
		t.Errorf("LastTurn = %+v, %v", turn, err)
	}
	if len(a.Alive()) != 0 {
		t.Error("an ended session's process must not be watched")
	}

	// Closing an interactive session's terminal still removes it.
	a.Normalize(hook(t, `{"session_id":"s","hook_event_name":"Stop","mc_agent_pid":2000000000}`), time.Now())
	if ev := a.Exited("s", time.Now()); !ev.Gone {
		t.Errorf("interactive = %+v", ev)
	}
}
