//go:build darwin

package paths

import "path/filepath"

// fallbackRuntimeDir is used when XDG_RUNTIME_DIR is unset, which is the
// normal case on macOS (launchd provides no runtime directory).
// ~/Library/Caches has the same "safe to delete" lifecycle as XDG_RUNTIME_DIR.
func fallbackRuntimeDir(home string) string {
	return filepath.Join(home, "Library", "Caches", "agent-mission-control", "run")
}

func stateHome(home string) string { return filepath.Join(home, "Library", "Application Support") }
