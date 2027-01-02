// push.go wires the push-based agents (Claude Code, omp, pi). They have no API
// to connect to: their hooks POST payloads to /hooks/<name>, and a sweep
// notices sessions whose agent process exited without saying so.

package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/rgolangh/agent-mission-control/internal/adapter"
	"github.com/rgolangh/agent-mission-control/internal/claudecode"
	"github.com/rgolangh/agent-mission-control/internal/omp"
)

// pushIdleAfter is how long a push adapter keeps state for a session whose
// process is gone or unknown and that sent nothing.
const pushIdleAfter = 24 * time.Hour

// sessionTracker is the per-session state a push adapter keeps.
type sessionTracker interface {
	// Alive reports, per session with a known agent process, whether it runs.
	Alive() map[string]bool
	// Exited ends a session whose process is gone and returns the event for
	// it: Gone, or Ended for one whose verdict should stay.
	Exited(key string, now time.Time) adapter.SourceEvent
	Forget(key string)
	ExpireIdle(now time.Time, idle time.Duration) []string
}

// hookAdapter turns one agent's hook payloads (of type P) into events.
type hookAdapter[P any] interface {
	adapter.TurnReader
	sessionTracker
	SessionKey(P) string
	Normalize(P, time.Time) (adapter.SourceEvent, bool)
}

// pushAgent is one push-based agent as serve wires it.
type pushAgent struct {
	name    string // adapter name: workflows are "<name>:<key>", hooks POST to /hooks/<name>
	process string // the agent's process name, for the log
	tracker sessionTracker
	hooks   http.HandlerFunc
	turns   adapter.TurnReader
}

// pushAgents lists every push-based agent. Adding one is a line here.
func (s *server) pushAgents() []pushAgent {
	return []pushAgent{
		newPushAgent(s, claudecode.Name, "claude", claudecode.New(), 4<<20),
		newPushAgent(s, omp.Name, "omp", omp.New(omp.Name), 1<<20),
		newPushAgent(s, omp.PiName, "pi", omp.New(omp.PiName), 1<<20),
	}
}

func newPushAgent[P any](s *server, name, process string, a hookAdapter[P], maxBody int64) pushAgent {
	return pushAgent{name: name, process: process, tracker: a, turns: a, hooks: hookHandler(s, name, a, maxBody)}
}

// hookHandler serves POST /hooks/<name>. It answers before applying, so a
// hook never waits on the store or the judge.
func hookHandler[P any](s *server, name string, a hookAdapter[P], maxBody int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var p P
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&p); err != nil {
			http.Error(w, "bad hook payload", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		key := a.SessionKey(p)
		if key == "" {
			return
		}
		id := name + ":" + key
		now := time.Now()
		if s.store.Touch(id, now) {
			s.logf("%s resumed after being flagged as hung", id)
		}
		ev, ok := a.Normalize(p, now)
		if !ok {
			return
		}
		rule := ""
		if ev.TurnEnded {
			rule = s.judge(a, &ev, id)
		}
		changed := s.store.Apply(ev)
		s.store.Bind(id, nil, name) // read-only: answered in the terminal
		if changed {
			s.logf("%s", changeLine(s.store, id, ev, rule, s.logText))
		}
	}
}

// sweep ends the workflows of push agents whose process exited (closing a
// terminal sends no session end), including ones restored from disk that no
// adapter knows, expires their idle adapter state, and
// expires completed workflows of every adapter.
func (s *server) sweep(agents []pushAgent, completedIdle time.Duration, now time.Time) {
	for _, id := range s.store.PruneIdle("", now, completedIdle) {
		for _, a := range agents {
			if key, ok := strings.CutPrefix(id, a.name+":"); ok {
				a.tracker.Forget(key)
			}
		}
		s.logf("%s expired completed workflow after %s idle", id, completedIdle)
	}
	for _, id := range s.store.DropExited() {
		s.logf("%s gone — its process exited while this daemon was not watching", id)
	}
	for _, a := range agents {
		for key, alive := range a.tracker.Alive() {
			if alive {
				continue
			}
			id, rule := a.name+":"+key, ""
			ev := a.tracker.Exited(key, now)
			if ev.TurnEnded {
				rule = s.judge(a.turns, &ev, id)
			}
			if s.store.Apply(ev) {
				s.logf("%s — %s process exited", changeLine(s.store, id, ev, rule, false), a.process)
			}
		}
		for _, key := range a.tracker.ExpireIdle(now, pushIdleAfter) {
			s.logf("%s:%s expired adapter state after %s idle", a.name, key, pushIdleAfter)
		}
	}
}
