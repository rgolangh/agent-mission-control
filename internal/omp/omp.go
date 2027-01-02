// Package omp is the adapter for pi and its fork omp (oh-my-pi), which kept
// pi's extension API: one extension and one adapter serve both, told apart
// by name (New). Like Claude Code, omp has no
// API to subscribe to, so it is push-based: the extension installed by
// `amc install --only omp` (integrations/omp/amc.mjs) runs inside every omp
// session and posts lifecycle events to the daemon's /hooks/omp endpoint;
// Adapter.Normalize maps each payload to a SourceEvent.
//
// Sources are read-only (CanReceiveInput false): omp has no way to inject
// an answer from outside, so the dashboard shows what it waits for and you
// answer in the terminal.
//
// omp events carry no session id, so the extension keys each session by
// `<pid>:<cwd>`; resuming a session makes a new workflow. Verified against
// omp 19.8.11 (live extension events).
package omp

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/rgolangh/agent-mission-control/internal/adapter"
	"github.com/rgolangh/agent-mission-control/internal/procs"
	"github.com/rgolangh/agent-mission-control/internal/terminal"
)

// Adapter names: workflows are "<name>:<pid>:<cwd>", and the extension
// posts to /hooks/<name>.
const (
	Name   = "omp"
	PiName = "pi"
)

// maxSessions bounds adapter-only state even if events arrive for sessions
// that never produce session_end. The daemon separately bounds workflows.
const maxSessions = 1000

// Payload is the event JSON the omp extension posts to /hooks/omp.
type Payload struct {
	SessionKey string `json:"session_key"` // "<pid>:<cwd>", from the extension
	Event      string `json:"event"`       // turn_start | tool_start | turn_end | session_end
	Cwd        string `json:"cwd"`
	PID        int    `json:"pid"`
	Title      string `json:"title"`

	Message    string `json:"message"`   // turn_end: the final assistant text
	ToolName   string `json:"tool_name"` // tool_start
	ToolCallID string `json:"tool_call_id"`
	StopReason string `json:"stop_reason"` // turn_end
	Model      string `json:"model"`

	TerminalKind    string `json:"terminal_kind"`
	TerminalAddress string `json:"terminal_address"`
	TerminalTarget  string `json:"terminal_target"`

	Input       int64 `json:"input"`
	CachedInput int64 `json:"cached_input"`
	Output      int64 `json:"output"`
}

type session struct {
	pid      int
	lastSeen time.Time
	hasAsk   string // tool_call_id of a pending ask, "" when none
	lastTurn adapter.TurnEnd
}

// Adapter keeps what it has learned about each session between events.
type Adapter struct {
	name     string
	mu       sync.Mutex
	sessions map[string]*session
}

// New returns an adapter reporting as name (Name or PiName).
func New(name string) *Adapter {
	return &Adapter{name: name, sessions: map[string]*session{}}
}

var _ adapter.TurnReader = (*Adapter)(nil)

func (a *Adapter) get(key string) *session {
	s, ok := a.sessions[key]
	if !ok {
		s = &session{}
		a.sessions[key] = s
	}
	return s
}

// SessionKey is the payload's session: workflows are "<name>:<key>".
func (a *Adapter) SessionKey(p Payload) string { return p.SessionKey }

// Normalize maps one extension event to a SourceEvent. ok is false for
// payloads that carry no workflow state.
func (a *Adapter) Normalize(p Payload, now time.Time) (adapter.SourceEvent, bool) {
	if p.SessionKey == "" || p.Event == "" {
		return adapter.SourceEvent{}, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.sessions[p.SessionKey]; !ok && len(a.sessions) >= maxSessions {
		return adapter.SourceEvent{}, false
	}
	s := a.get(p.SessionKey)
	s.lastSeen = now
	if p.PID > 0 {
		s.pid = p.PID
	}

	ev := adapter.SourceEvent{
		Adapter:   a.name,
		SourceID:  p.SessionKey,
		Location:  p.Cwd,
		PID:       s.pid,
		Title:     p.Title,
		Timestamp: now,
	}
	if p.TerminalKind != "" {
		ev.Terminal = &terminal.Terminal{
			Kind: p.TerminalKind, Address: p.TerminalAddress, Target: p.TerminalTarget,
		}
	}

	switch p.Event {
	case "turn_start":
		ev.Status, ev.Message = adapter.StatusRunning, "working"
		s.lastTurn = adapter.TurnEnd{}

	case "tool_start":
		if p.ToolName == "ask" {
			id := p.ToolCallID
			if id == "" {
				id = p.SessionKey + "/question"
			}
			ev.Status = adapter.StatusNeedsInput
			ev.Ask = &adapter.Ask{
				ID:   id,
				Kind: adapter.AskKindQuestion,
				Questions: []adapter.AskQuestion{{
					Question: "omp asked a question (see its terminal)",
					FreeText: true,
				}},
			}
			ev.Message = "asked: see the omp terminal"
			s.hasAsk = id
		} else {
			ev.Status, ev.Message = adapter.StatusRunning, "working"
		}

	case "turn_end":
		// omp's stopReason is richer than the judge's finish vocabulary:
		// aborted/error turns carry hard facts the judge's early rules key
		// on, and toolUse is the judge's "tool-calls" (turn handed back
		// mid-loop, not a reply).
		te := adapter.TurnEnd{
			Text:    p.Message,
			Finish:  p.StopReason,
			Replied: p.Message != "",
		}
		switch p.StopReason {
		case "aborted":
			te.Finish, te.Error = "", adapter.TurnErrorAborted
		case "error":
			te.Finish, te.Error, te.ErrorMessage = "", adapter.TurnErrorAPI, p.Message
			te.Replied = false
		case "toolUse":
			te.Finish = "tool-calls"
		}
		s.lastTurn = te
		ev.Status, ev.Message, ev.TurnEnded = adapter.StatusUnknown, "went idle", true
		if s.hasAsk != "" {
			ev.Resolves, s.hasAsk = s.hasAsk, ""
		}
		if p.Input > 0 || p.Output > 0 || p.CachedInput > 0 {
			ev.TokenUsage = &adapter.TokenUsage{
				Input:       p.Input,
				CachedInput: p.CachedInput,
				Output:      p.Output,
				ObservedAt:  now,
			}
		}

	case "session_end":
		delete(a.sessions, p.SessionKey)
		ev.Status, ev.Message, ev.Gone = adapter.StatusDone, "session ended", true

	default:
		return adapter.SourceEvent{}, false
	}
	return ev, true
}

// Alive reports, for each session whose omp process is known, whether it
// still runs. A killed omp sends no session_end; this is how the daemon
// notices.
func (a *Adapter) Alive() map[string]bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := map[string]bool{}
	for id, s := range a.sessions {
		if s.pid > 0 {
			out[id] = procs.Alive(s.pid)
		}
	}
	return out
}

// Exited returns the event for a session whose process is gone without a
// session_end: its workflow goes with it.
func (a *Adapter) Exited(key string, now time.Time) adapter.SourceEvent {
	a.Forget(key)
	return adapter.SourceEvent{Adapter: a.name, SourceID: key, Status: adapter.StatusDone, Gone: true, Timestamp: now}
}

// Forget drops a session's state (after the daemon removed its workflow).
func (a *Adapter) Forget(id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.sessions, id)
}

// ExpireIdle drops adapter state for old sessions without a live omp
// process. Live processes are retained even if a long turn emits no events.
// Returns the expired session keys.
func (a *Adapter) ExpireIdle(now time.Time, idle time.Duration) []string {
	if idle <= 0 {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	var expired []string
	for id, s := range a.sessions {
		if s.lastSeen.IsZero() || now.Sub(s.lastSeen) < idle || (s.pid > 0 && procs.Alive(s.pid)) {
			continue
		}
		delete(a.sessions, id)
		expired = append(expired, id)
	}
	sort.Strings(expired)
	return expired
}

// LastTurn returns how the session's last turn ended, as reported by the
// turn_end event. The TurnEnd is complete in the event itself, so unlike
// the Claude Code adapter there is nothing to read from disk.
func (a *Adapter) LastTurn(ctx context.Context, sessionKey string) (adapter.TurnEnd, error) {
	a.mu.Lock()
	s, ok := a.sessions[sessionKey]
	var turn adapter.TurnEnd
	if ok {
		turn = s.lastTurn
	}
	a.mu.Unlock()
	if !ok {
		return adapter.TurnEnd{}, fmt.Errorf("no session known for %s", sessionKey)
	}
	return turn, nil
}
