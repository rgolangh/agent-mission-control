//go:build !linux && !darwin

package main

// platformStatus describes how this platform runs the daemon, in the words
// `amc doctor` prints next to each ok/FAIL line. There is no user service
// manager here, so install writes files only and the user starts amc.
func platformStatus() doctorStatus {
	return doctorStatus{
		ServiceWhat: "no user service manager on this platform",
		StartHint:   "run `amc serve -discover` yourself",
		LogHint:     "the platform is unsupported: start amc yourself",
		RestartHint: "restart amc yourself",
	}
}
