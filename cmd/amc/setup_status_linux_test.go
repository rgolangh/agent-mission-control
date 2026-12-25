//go:build linux

package main

import "testing"

// The literals doctor printed before the platform split. Linux output must not
// change: these are golden strings, not a re-statement of the implementation.
func TestLinuxDoctorStatusGolden(t *testing.T) {
	st := platformStatus()
	checks := map[string]string{
		"ServiceWhat": st.ServiceWhat,
		"StartHint":   st.StartHint,
		"LogHint":     st.LogHint,
		"RestartHint": st.RestartHint,
	}
	want := map[string]string{
		"ServiceWhat": "service agent-mission-control.service is running",
		"StartHint":   "amc install, or: systemctl --user enable --now agent-mission-control",
		"LogHint":     "is the service running? journalctl --user -u agent-mission-control.service",
		"RestartHint": "systemctl --user restart agent-mission-control.service",
	}
	for k, got := range checks {
		if got != want[k] {
			t.Errorf("%s = %q, want %q", k, got, want[k])
		}
	}
	// Linux keeps the XDG_RUNTIME_DIR check (no note, no socket-length check).
	if st.RunDirNote != "" || st.SocketCheck != "" || st.SocketFix != "" {
		t.Errorf("Linux has no runtime-dir note or socket check, got %+v", st)
	}
}
