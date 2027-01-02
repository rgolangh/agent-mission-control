//go:build !linux && !darwin

package paths

import "path/filepath"

// fallbackRuntimeDir mirrors the Linux XDG cache location on platforms this
// project does not support yet; it only has to keep the build working.
func fallbackRuntimeDir(home string) string {
	return filepath.Join(home, ".cache", "agent-mission-control", "run")
}

func stateHome(home string) string { return filepath.Join(home, ".local", "state") }
