// Package paths locates agent-mission-control's per-user runtime files. They live
// in $XDG_RUNTIME_DIR (/run/user/<uid>, mode 0700): only this user can reach
// them, so the Unix socket and token files need no further authentication,
// and nobody else can squat the socket before the daemon starts. macOS has no
// runtime directory, so there the fallback is ~/Library/Caches.
package paths

import (
	"fmt"
	"os"
	"path/filepath"
)

// RuntimeDir is $XDG_RUNTIME_DIR/agent-mission-control. Without XDG_RUNTIME_DIR
// (no systemd login session, and always on macOS) it falls back to a per-user
// directory: ~/.cache/agent-mission-control/run on Linux,
// ~/Library/Caches/agent-mission-control/run on macOS.
func RuntimeDir() string {
	if d := os.Getenv("XDG_RUNTIME_DIR"); d != "" {
		return filepath.Join(d, "agent-mission-control")
	}
	home, _ := os.UserHomeDir()
	return fallbackRuntimeDir(home)
}

// Socket is the daemon's Unix socket: CLI, hooks and MCP talk to it.
func Socket() string { return filepath.Join(RuntimeDir(), "api.sock") }

// Token is the bearer token the daemon requires on its TCP port (used by
// clients that can't speak to a Unix socket, like the QML widget).
func Token() string { return filepath.Join(RuntimeDir(), "token") }

// State is where the daemon keeps workflow state across restarts:
// $XDG_STATE_HOME (~/.local/state, or ~/Library/Application Support on macOS)
// /agent-mission-control/state.json. Unlike the runtime dir it outlives a
// logout. "" (nothing is kept) if there is no home directory.
func State() string {
	d := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(d) { // unset, or invalid per the XDG spec
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		d = stateHome(home)
	}
	return filepath.Join(d, "agent-mission-control", "state.json")
}

// BridgeToken is where the OpenCode bridge plugin running in process pid
// writes the token its port requires.
func BridgeToken(pid int) string {
	return filepath.Join(RuntimeDir(), "opencode", fmt.Sprintf("%d.token", pid))
}

// EnsureRuntimeDir creates RuntimeDir with mode 0700 and refuses a directory
// that is not owned by this user, is a symlink, or is accessible to others:
// the socket and tokens inside are only as private as the directory. A parent
// someone else could write to is refused for the same reason, unless the
// kernel stops them renaming our entry.
func EnsureRuntimeDir() error {
	d := RuntimeDir()
	if err := os.MkdirAll(d, 0o700); err != nil {
		return err
	}
	// Whoever can write to the parent can rename the leaf away and put their
	// own directory in its place, so the parent has to be safe too.
	parent, err := os.Stat(filepath.Dir(d))
	if err != nil {
		return err
	}
	if !parentIsSafe(parent) {
		return fmt.Errorf("%s can be modified by other users; refusing to use it", filepath.Dir(d))
	}
	st, err := os.Lstat(d)
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s is a symlink; refusing to use it", d)
	}
	if !ownedByUser(st) {
		return fmt.Errorf("%s is not owned by this user; refusing to use it", d)
	}
	if st.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%s is accessible to other users (mode %v); refusing to use it", d, st.Mode().Perm())
	}
	return nil
}

// parentIsSafe reports whether st, a directory that contains our runtime dir,
// is one where other users cannot rename or replace that entry: nobody but the
// owner can write to it, or it is sticky, which makes the kernel refuse a
// rename by anyone but the entry's owner (that is what makes /tmp usable as
// XDG_RUNTIME_DIR). Ownership alone grants nothing here: a user-owned but
// group- or world-writable parent can still be renamed in by anyone who can
// write to it, and /tmp itself is root-owned yet unsafe without the sticky bit.
func parentIsSafe(st os.FileInfo) bool {
	return st.Mode().Perm()&0o022 == 0 || st.Mode()&os.ModeSticky != 0
}

// ReadSecret reads a token file, refusing one that others could read.
func ReadSecret(path string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if st.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("%s is readable by other users (mode %v); ignoring it", path, st.Mode().Perm())
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	s := string(b)
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == '\r' || s[len(s)-1] == ' ') {
		s = s[:len(s)-1]
	}
	return s, nil
}
