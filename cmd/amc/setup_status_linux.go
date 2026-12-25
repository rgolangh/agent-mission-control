//go:build linux

package main

import "os/exec"

// platformStatus describes how this platform runs the daemon, in the words
// `amc doctor` prints next to each ok/FAIL line.
func platformStatus() doctorStatus {
	return doctorStatus{
		ServiceWhat: "service agent-mission-control.service is running",
		StartHint:   "amc install, or: systemctl --user enable --now agent-mission-control",
		LogHint:     "is the service running? journalctl --user -u agent-mission-control.service",
		RestartHint: "systemctl --user restart agent-mission-control.service",
		Active:      exec.Command("systemctl", "--user", "is-active", "--quiet", "agent-mission-control.service").Run() == nil,
	}
}
