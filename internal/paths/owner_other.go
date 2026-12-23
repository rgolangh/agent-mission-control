//go:build !unix

package paths

import "os"

// ownedByUser cannot tell owners here, so it leaves the check to the
// directory's mode.
func ownedByUser(st os.FileInfo) bool { return true }
