//go:build linux || darwin

package procs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestParentOfSelf(t *testing.T) {
	if got, want := Parent(os.Getpid()), os.Getppid(); got != want {
		t.Errorf("Parent(self) = %d, want %d", got, want)
	}
}

func TestNameOfSelf(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	base := filepath.Base(exe)
	name := Name(os.Getpid())
	if name == "" {
		t.Fatal("Name(self) is empty")
	}
	// Both /proc/<pid>/comm and P_comm truncate the executable's base name
	// (15 and 16 bytes), so the recorded name must be a prefix of it.
	if !strings.HasPrefix(strings.ToLower(base), strings.ToLower(name)) {
		t.Errorf("Name(self) = %q, not a prefix of executable base name %q", name, base)
	}
}

func TestAliveOfSelf(t *testing.T) {
	if !Alive(os.Getpid()) {
		t.Error("Alive(self) = false")
	}
}

func TestAliveOfReapedChild(t *testing.T) {
	cmd := exec.Command("/bin/sh", "-c", "exit 0")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if Alive(cmd.Process.Pid) {
		t.Errorf("Alive(%d) = true after the child was reaped", cmd.Process.Pid)
	}
}

func TestAliveOfImpossiblePid(t *testing.T) {
	for _, pid := range []int{1 << 30, 0, -1} {
		if Alive(pid) {
			t.Errorf("Alive(%d) = true", pid)
		}
	}
}

func TestAncestorsOfSelf(t *testing.T) {
	got := Ancestors(os.Getpid())
	if len(got) == 0 || got[0] != os.Getpid() {
		t.Fatalf("Ancestors(self) = %v, want it to start with %d", got, os.Getpid())
	}
	if len(got) < 2 || got[1] != os.Getppid() {
		t.Errorf("Ancestors(self) = %v, want the parent %d second", got, os.Getppid())
	}
	seen := map[int]bool{}
	for _, p := range got {
		if p <= 1 {
			t.Errorf("Ancestors(self) = %v, includes init or an invalid pid", got)
		}
		if seen[p] {
			t.Errorf("Ancestors(self) = %v, repeats %d", got, p)
		}
		seen[p] = true
	}
}
