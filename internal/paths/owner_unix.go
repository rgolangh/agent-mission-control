//go:build unix

package paths

import (
	"os"
	"syscall"
)

// ownedByUser reports whether the file's uid is this process's.
func ownedByUser(st os.FileInfo) bool {
	s, ok := st.Sys().(*syscall.Stat_t)
	return ok && int(s.Uid) == os.Getuid()
}
