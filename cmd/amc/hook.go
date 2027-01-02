package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rgolangh/agent-mission-control/internal/claudecode"
	"github.com/rgolangh/agent-mission-control/internal/daemon"
	"github.com/rgolangh/agent-mission-control/internal/procs"
	"github.com/rgolangh/agent-mission-control/internal/terminal"
)

// hookTimeout bounds how long a hook may delay the agent. Claude Code waits
// for hook commands; a daemon that is down or slow must cost next to nothing.
const hookTimeout = 400 * time.Millisecond

// hook is run by an agent's hook system (Claude Code: see
// integrations/claude-code). It reads the hook's JSON payload from stdin,
// strips it to what the daemon needs (claudecode.Minimize: no prompts beyond
// a title, no file contents, no command output), adds which process sent it,
// and posts it to the daemon's Unix socket. It never prints and always exits
// 0: a hook's output and exit status can steer the agent, and this one must
// only ever observe.
//
//	amc hook [-addr ADDR] [-log FILE] claude-code
func hook(args []string) error {
	fs := flag.NewFlagSet("hook", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	addr := fs.String("addr", daemon.DefaultAddr(), "daemon address")
	logFile := fs.String("log", "", "also append each minimized payload to this file (debugging)")
	if fs.Parse(args) != nil || fs.NArg() != 1 || fs.Arg(0) != "claude-code" {
		return nil
	}

	raw, err := io.ReadAll(io.LimitReader(os.Stdin, 4<<20))
	if err != nil || len(raw) == 0 {
		return nil
	}
	var payload map[string]any
	if json.Unmarshal(raw, &payload) != nil {
		return nil
	}

	// The hook runs as a child (often via a shell) of the claude process.
	// Its PID lets the daemon notice a session that died without a
	// SessionEnd, and find the terminal window it runs in.
	if p := findClaude(procs.Ancestors(os.Getppid()), procs.Name, procs.Exe); p != 0 {
		payload["mc_agent_pid"] = p
	}
	// The hook runs in the agent's terminal, which tells it (fresh, on every
	// event) how to bring the agent's tab forward.
	if t := terminal.Detect(os.Getenv); t != nil {
		payload["mc_terminal"] = t
	}
	if unattended(os.Getenv) {
		payload["mc_headless"] = true
	}
	payload = claudecode.Minimize(payload)

	if *logFile != "" {
		if f, err := os.OpenFile(*logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
			var line bytes.Buffer
			if b, err := json.Marshal(payload); err == nil && json.Compact(&line, b) == nil {
				f.Write(append(line.Bytes(), '\n'))
			}
			f.Close()
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), hookTimeout)
	defer cancel()
	_ = daemon.Call(ctx, http.MethodPost, *addr, "/hooks/claude-code", payload, nil)
	return nil
}

// unattended reports whether this hook runs for a Claude Code session nobody
// sits at (claude -p): a permission it asks for is refused, not answered.
// The payload does not say, but the environment Claude Code gives its hooks
// does (checked on 2.1.358: "0" for claude -p, "1" for an interactive
// session). Versions that don't set it are told apart by the entrypoint,
// which a claude -p started from inside another session inherits, so it only
// decides when the better signal is missing. Unknown means attended: a missed
// "needs you" is worse than a spare one.
func unattended(getenv func(string) string) bool {
	if v := getenv("CLAUDE_CODE_SESSION_ATTENDED"); v != "" {
		return v == "0"
	}
	return getenv("CLAUDE_CODE_ENTRYPOINT") == "sdk-cli"
}

// findClaude returns the first pid in pids that is Claude Code, or 0. The
// install decides the name: an npm install is claude on Linux and claude.exe
// on macOS (the kernel names the process after the resolved executable), and
// the native installer's executable is named after its version, so there the
// path is the only signal.
func findClaude(pids []int, name, exe func(int) string) int {
	for _, p := range pids {
		if n := name(p); n == "claude" || n == "claude.exe" {
			return p
		}
		if isClaudeExe(exe(p)) {
			return p
		}
	}
	return 0
}

func isClaudeExe(path string) bool {
	switch filepath.Base(path) {
	case "claude", "claude.exe":
		return true
	}
	// ~/.local/share/claude/versions/<X.Y.Z>: the native installer.
	return strings.Contains(path, "/claude/versions/")
}
