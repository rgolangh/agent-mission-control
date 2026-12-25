//go:build !linux && !darwin

package discovery

// platformEnumerate finds nothing: this platform is not supported yet.
func platformEnumerate(procRoot string, match func(ProcInfo) bool) []candidate {
	return nil
}
