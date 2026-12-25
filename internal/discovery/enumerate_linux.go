//go:build linux

package discovery

// platformEnumerate maps listening sockets to processes through /proc.
func platformEnumerate(procRoot string, match func(ProcInfo) bool) []candidate {
	return enumerateProcfs(procRoot, match)
}
