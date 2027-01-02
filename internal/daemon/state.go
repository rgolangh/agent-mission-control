// state.go keeps the workflow table across daemon restarts (Save, Restore).
//
// What is saved is what the list shows: identity, title, location, status,
// the one-line message and when things happened. Not saved: pending asks
// (they may have been answered meanwhile; the source reports them again),
// the text of earlier transitions, token usage, and anything that delivers
// input. Titles and messages are agent text that can quote secrets, so the
// file is readable by this user only, like the agents' own transcripts.

package daemon

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/rgolangh/agent-mission-control/internal/adapter"
	"github.com/rgolangh/agent-mission-control/internal/procs"
	"github.com/rgolangh/agent-mission-control/internal/terminal"
)

const (
	stateVersion  = 1
	maxStateBytes = 32 << 20
	restoredStale = "restored after a daemon restart; not heard from since"
)

type stateFile struct {
	Version   int             `json:"version"`
	Workflows []savedWorkflow `json:"workflows"`
}

type savedWorkflow struct {
	ID           string             `json:"id"`
	Adapter      string             `json:"adapter"`
	SourceID     string             `json:"source_id"`
	Status       adapter.Status     `json:"status"`
	Message      string             `json:"message"`
	Title        string             `json:"title,omitempty"`
	Location     string             `json:"location,omitempty"`
	Origin       string             `json:"origin,omitempty"`
	Headless     bool               `json:"headless,omitempty"`
	Ended        bool               `json:"ended,omitempty"`
	StartedAt    time.Time          `json:"started_at"`
	UpdatedAt    time.Time          `json:"updated_at"`
	LastActivity time.Time          `json:"last_activity"`
	PID          int                `json:"pid,omitempty"`
	PIDStart     uint64             `json:"pid_start,omitempty"`
	Terminal     *terminal.Terminal `json:"terminal,omitempty"`
	History      []Transition       `json:"history,omitempty"`
}

// Save writes the table to path if it changed since the last Save. The write
// is atomic: a crash leaves the previous file or the new one, never half.
func (s *Store) Save(path string) error {
	b, err := json.Marshal(s.snapshot())
	if err != nil {
		return err
	}
	s.mu.RLock()
	same := bytes.Equal(b, s.saved)
	s.mu.RUnlock()
	if same {
		return nil
	}
	if err := writePrivate(path, b); err != nil {
		return err
	}
	s.mu.Lock()
	s.saved = b
	s.mu.Unlock()
	return nil
}

func (s *Store) snapshot() stateFile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := stateFile{Version: stateVersion, Workflows: make([]savedWorkflow, 0, len(s.m))}
	for _, w := range s.m {
		sw := savedWorkflow{
			ID: w.ID, Adapter: w.Adapter, SourceID: w.SourceID,
			Status: w.Status, Message: w.Message, Title: w.Title, Location: w.Location,
			Origin: w.Origin, Headless: w.Headless, Ended: w.Ended,
			StartedAt: w.StartedAt, UpdatedAt: w.UpdatedAt,
			// To the minute: streaming output touches it constantly, and only
			// retention reads it back.
			LastActivity: w.LastActivity.Truncate(time.Minute),
			PID:          w.srcPID, PIDStart: w.srcStart, Terminal: w.Terminal,
		}
		for _, t := range w.History {
			t.Message = ""
			sw.History = append(sw.History, t)
		}
		out.Workflows = append(out.Workflows, sw)
	}
	sort.Slice(out.Workflows, func(i, j int) bool { return out.Workflows[i].ID < out.Workflows[j].ID })
	return out
}

// Restore loads what Save wrote into an empty store and returns how many
// workflows it kept. Nothing restored can be acted on until its source reports
// again: no input is bound, and a workflow that was running or waiting is
// marked stale, since that is exactly what may have changed meanwhile. One
// whose process is gone is dropped, as if the daemon had watched it exit. No
// file is not an error; a file it can't use is set aside as path.bad.
func (s *Store) Restore(path string, now time.Time) (int, error) {
	f, err := readState(path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		if os.Rename(path, path+".bad") == nil {
			err = fmt.Errorf("%w (kept as %s.bad)", err, path)
		}
		return 0, err
	}
	s.mu.Lock()
	for _, sw := range f.Workflows {
		if len(s.m) >= maxWorkflowsTotal {
			break
		}
		if w := sw.workflow(now); w != nil {
			s.m[w.ID] = w
		}
	}
	s.mu.Unlock()
	s.DropExited()
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.m), nil
}

func readState(path string) (stateFile, error) {
	var f stateFile
	st, err := os.Stat(path)
	if err != nil {
		return f, err
	}
	if st.Size() > maxStateBytes {
		return f, fmt.Errorf("%s is too large (%d bytes)", path, st.Size())
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return f, err
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return f, fmt.Errorf("%s is damaged: %w", path, err)
	}
	if f.Version != stateVersion {
		return f, fmt.Errorf("%s has version %d, this daemon reads %d", path, f.Version, stateVersion)
	}
	return f, nil
}

// workflow rebuilds one entry, or nil if it is not one Save could have written.
func (sw savedWorkflow) workflow(now time.Time) *Workflow {
	switch sw.Status {
	case adapter.StatusRunning, adapter.StatusNeedsInput, adapter.StatusStuck, adapter.StatusDone, adapter.StatusFailed:
	default:
		return nil
	}
	if sw.Adapter == "" || sw.SourceID == "" || sw.ID == "" {
		return nil
	}
	w := &Workflow{
		ID: sw.ID, Adapter: sw.Adapter, SourceID: sw.SourceID,
		Status: sw.Status, Message: adapter.CleanText(sw.Message),
		Title: adapter.CleanText(sw.Title), Location: adapter.CleanText(sw.Location),
		Origin: sw.Origin, Headless: sw.Headless, Ended: sw.Ended,
		StartedAt: sw.StartedAt, UpdatedAt: sw.UpdatedAt, LastActivity: sw.LastActivity,
		History: sw.History,
		srcPID:  sw.PID, srcStart: sw.PIDStart, restored: true,
	}
	if w.UpdatedAt.After(now) { // the clock went back: don't keep it for longer than a fresh one
		w.UpdatedAt = now
	}
	if w.LastActivity.Before(w.UpdatedAt) || w.LastActivity.After(now) {
		w.LastActivity = w.UpdatedAt
	}
	if len(w.History) > maxHistory {
		w.History = w.History[len(w.History)-maxHistory:]
	}
	if sw.Terminal.Valid() {
		w.Terminal = sw.Terminal
	}
	if w.srcPID > 0 {
		w.PIDs = procs.Ancestors(w.srcPID)
	}
	if !w.Ended && (w.Status == adapter.StatusRunning || w.Status == adapter.StatusNeedsInput) {
		w.Stale, w.StaleReason = true, restoredStale
	}
	return w
}

// DropExited ends restored workflows whose process is gone. The adapters only
// watch processes they have heard from since the daemon started, so until a
// restored workflow's source reports again this is what notices. A headless
// one keeps its verdict. Returns the IDs dropped.
func (s *Store) DropExited() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var dropped []string
	for id, w := range s.m {
		if !w.restored || w.srcPID <= 0 || sameProcess(w.srcPID, w.srcStart) {
			continue
		}
		if w.Headless {
			if w.Status == adapter.StatusRunning || w.Status == adapter.StatusNeedsInput {
				w.transition(adapter.StatusStuck, "exited while the daemon was not running; outcome unknown", w.UpdatedAt)
			}
			w.Ended, w.Stale, w.StaleReason = true, false, ""
			w.PIDs, w.Terminal, w.srcPID, w.srcStart = nil, nil, 0, 0
			continue
		}
		s.deleteWorkflowLocked(id)
		dropped = append(dropped, id)
	}
	sort.Strings(dropped)
	return dropped
}

func sameProcess(pid int, start uint64) bool {
	return procs.Alive(pid) && (start == 0 || procs.StartTime(pid) == start)
}

// writePrivate replaces path with b, readable by this user only.
func writePrivate(path string, b []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, filepath.Base(path)+".tmp*") // 0600, and never follows a planted name
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // a no-op once renamed
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
