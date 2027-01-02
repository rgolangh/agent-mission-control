//go:build linux

package paths

import "path/filepath"

// fallbackRuntimeDir is used when XDG_RUNTIME_DIR is unset. An XDG cache
// directory has the same "safe to delete" lifecycle as a runtime directory.
func fallbackRuntimeDir(home string) string {
	return filepath.Join(home, ".cache", "agent-mission-control", "run")
}

func stateHome(home string) string { return filepath.Join(home, ".local", "state") }
