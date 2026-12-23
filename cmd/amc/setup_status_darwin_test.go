//go:build darwin

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/rgolangh/agent-mission-control/internal/install"
	"github.com/rgolangh/agent-mission-control/internal/paths"
)

func TestDarwinDoctorStatusWithoutXDG(t *testing.T) {
	// Not t.TempDir(): its /var/folders path is longer than macOS's 103-byte
	// socket limit, which would mask the ordinary case. Nothing is written.
	home := "/tmp/amc-doctor-" + strconv.Itoa(os.Getpid())
	t.Setenv("HOME", home)
	t.Setenv("XDG_RUNTIME_DIR", "")
	st := platformStatus()

	runDir := filepath.Join(home, "Library", "Caches", "agent-mission-control", "run")
	if !strings.Contains(st.RunDirNote, runDir) || !strings.Contains(st.RunDirNote, "no XDG_RUNTIME_DIR on macOS") {
		t.Errorf("RunDirNote = %q, want it to name %s and why", st.RunDirNote, runDir)
	}
	if strings.Contains(st.RunDirNote, "re-run amc install") {
		t.Errorf("without XDG_RUNTIME_DIR there is nothing baked in to re-install: %q", st.RunDirNote)
	}

	plist := filepath.Join(home, "Library", "LaunchAgents", install.LaunchdLabel+".plist")
	if !strings.Contains(st.ServiceWhat, install.LaunchdLabel) {
		t.Errorf("ServiceWhat = %q, want the LaunchAgent label", st.ServiceWhat)
	}
	if !strings.Contains(st.StartHint, "launchctl bootstrap") || !strings.Contains(st.StartHint, plist) {
		t.Errorf("StartHint = %q, want the plist path", st.StartHint)
	}
	log := filepath.Join(home, "Library", "Logs", "agent-mission-control.log")
	if !strings.Contains(st.LogHint, "tail") || !strings.Contains(st.LogHint, log) {
		t.Errorf("LogHint = %q, want the log path", st.LogHint)
	}
	target := "gui/" + strconv.Itoa(os.Getuid()) + "/" + install.LaunchdLabel
	if !strings.Contains(st.RestartHint, "launchctl kickstart -k "+target) {
		t.Errorf("RestartHint = %q, want launchctl kickstart of %s", st.RestartHint, target)
	}
	if strings.Contains(st.StartHint+st.LogHint+st.RestartHint, "systemctl") {
		t.Error("systemctl hints on macOS")
	}
	if st.SocketCheck != "" {
		t.Errorf("a short socket path must not fail: %q", st.SocketCheck)
	}

	// Active is the real job state: false unless the LaunchAgent is loaded.
	if exec.Command("launchctl", "print", target).Run() == nil {
		t.Skip("the LaunchAgent is loaded on this machine; the not-loaded case cannot be observed")
	}
	if st.Active {
		t.Error("Active must be false when launchctl print fails")
	}
}

func TestDarwinDoctorStatusWithXDGSaysReinstall(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/501")
	st := platformStatus()
	if !strings.Contains(st.RunDirNote, filepath.Join("/run/user/501", "agent-mission-control")) {
		t.Errorf("RunDirNote = %q, want the XDG runtime dir", st.RunDirNote)
	}
	// The plist bakes XDG_RUNTIME_DIR in, so changing it needs a re-install;
	// otherwise the CLI and the daemon silently use different sockets.
	if !strings.Contains(st.RunDirNote, "re-run amc install") {
		t.Errorf("RunDirNote = %q, want the re-install warning", st.RunDirNote)
	}
	// XDG_RUNTIME_DIR is set here, so claiming otherwise would send the reader
	// looking for a variable that is right in front of them.
	if strings.Contains(st.RunDirNote, "no XDG_RUNTIME_DIR") {
		t.Errorf("RunDirNote = %q, but XDG_RUNTIME_DIR is set", st.RunDirNote)
	}
}

func TestDarwinDoctorStatusFlagsTooLongSocketPath(t *testing.T) {
	// macOS sun_path is 104 bytes including the NUL, so a socket path of
	// more than 103 bytes cannot bind.
	t.Setenv("XDG_RUNTIME_DIR", "/tmp/"+strings.Repeat("x", 74))
	st := platformStatus()
	if len(paths.Socket()) <= 103 {
		t.Fatalf("test setup: socket path %q is only %d bytes", paths.Socket(), len(paths.Socket()))
	}
	if st.SocketCheck == "" {
		t.Fatal("an over-long socket path cannot bind on macOS; doctor must flag it")
	}
	if !strings.Contains(st.SocketCheck, strconv.Itoa(len(paths.Socket()))) || !strings.Contains(st.SocketCheck, "103") {
		t.Errorf("SocketCheck = %q, want the length and the limit", st.SocketCheck)
	}
	if !strings.Contains(st.SocketFix, "XDG_RUNTIME_DIR") || !strings.Contains(st.SocketFix, "amc install") {
		t.Errorf("SocketFix = %q, want a shorter XDG_RUNTIME_DIR and a re-install", st.SocketFix)
	}
}
