//go:build darwin

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"github.com/rgolangh/agent-mission-control/internal/install"
	"github.com/rgolangh/agent-mission-control/internal/paths"
)

// platformStatus describes how this platform runs the daemon, in the words
// `amc doctor` prints next to each ok/FAIL line.
func platformStatus() doctorStatus {
	uid := strconv.Itoa(os.Getuid())
	target := "gui/" + uid + "/" + install.LaunchdLabel
	note := "runtime files live in " + paths.RuntimeDir()
	if os.Getenv("XDG_RUNTIME_DIR") != "" {
		// install bakes XDG_RUNTIME_DIR into the plist; a changed value means
		// the daemon and the CLI would look at different sockets.
		note += " (from XDG_RUNTIME_DIR); the LaunchAgent reads it from the plist written by amc install — re-run amc install after changing it"
	} else {
		note += " (there is no XDG_RUNTIME_DIR on macOS)"
	}
	st := doctorStatus{
		RunDirNote:  note,
		ServiceWhat: "service " + install.LaunchdLabel + " is running",
		StartHint:   "amc install, or: launchctl bootstrap gui/" + uid + " " + plistPath(),
		LogHint:     "is the service running? tail -n 50 " + logPath(),
		RestartHint: "launchctl kickstart -k " + target,
		Active:      exec.Command("launchctl", "print", target).Run() == nil,
	}
	if n := len(paths.Socket()); n > 103 { // sun_path is 104 bytes including the NUL
		st.SocketCheck = "socket path is " + strconv.Itoa(n) + " bytes (macOS allows at most 103)"
		// $TMPDIR is the user's own 0700 directory (/var/folders/…/T), so it
		// is short and cannot be squatted by another local user, unlike a
		// predictable path in world-writable /tmp.
		st.SocketFix = "set XDG_RUNTIME_DIR to a shorter directory (e.g. $TMPDIR/amc-" + uid + ") and re-run amc install"
	}
	return st
}

// plistPath is where amc install writes the LaunchAgent. The tarball's
// portable plist goes to the same place for a manual launchctl bootstrap.
func plistPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "~/Library/LaunchAgents/" + install.LaunchdLabel + ".plist"
	}
	return filepath.Join(home, "Library", "LaunchAgents", install.LaunchdLabel+".plist")
}

func logPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "~/Library/Logs/agent-mission-control.log"
	}
	return filepath.Join(home, "Library", "Logs", "agent-mission-control.log")
}
