//go:build linux

package paths

import (
	"path/filepath"
	"testing"
)

func TestRuntimeDirFallsBackToCache(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_RUNTIME_DIR", "")

	want := filepath.Join(home, ".cache", "agent-mission-control", "run")
	if got := RuntimeDir(); got != want {
		t.Errorf("RuntimeDir() = %q, want %q", got, want)
	}
}
