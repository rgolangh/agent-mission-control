//go:build darwin

package procs

import (
	"os"
	"path/filepath"
	"testing"
)

// Exe is the path execve received: no symlink resolution, and relative when
// the caller passed a relative path. Here go test starts this binary by an
// absolute path, so the value is absolute, but only the base name is a
// property of Exe itself.
func TestExeOfSelf(t *testing.T) {
	got := Exe(os.Getpid())
	if got == "" {
		t.Fatalf("Exe(self) = %q, want the path of this test binary", got)
	}
	if want := filepath.Base(os.Args[0]); filepath.Base(got) != want {
		t.Errorf("Exe(self) = %q, want it to end in %q", got, want)
	}
}

func TestExeOfMissingProcess(t *testing.T) {
	for _, pid := range []int{0, -1, 1 << 30} {
		if got := Exe(pid); got != "" {
			t.Errorf("Exe(%d) = %q, want empty", pid, got)
		}
	}
}

func TestParentOfInit(t *testing.T) {
	// launchd is pid 1 and has no parent; sysctl reports ppid 0.
	if got := Parent(1); got != 0 {
		t.Errorf("Parent(1) = %d, want 0", got)
	}
}

func TestNameOfMissingProcess(t *testing.T) {
	if got := Name(1 << 30); got != "" {
		t.Errorf("Name(1<<30) = %q, want empty", got)
	}
}
