//go:build linux || darwin

package paths

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRuntimeDirHonoursXDGRuntimeDir(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", base)

	if got, want := RuntimeDir(), filepath.Join(base, "agent-mission-control"); got != want {
		t.Errorf("RuntimeDir() = %q, want %q", got, want)
	}
	if got, want := Socket(), filepath.Join(base, "agent-mission-control", "api.sock"); got != want {
		t.Errorf("Socket() = %q, want %q", got, want)
	}
	if got, want := Token(), filepath.Join(base, "agent-mission-control", "token"); got != want {
		t.Errorf("Token() = %q, want %q", got, want)
	}
	if got, want := BridgeToken(42), filepath.Join(base, "agent-mission-control", "opencode", "42.token"); got != want {
		t.Errorf("BridgeToken(42) = %q, want %q", got, want)
	}
}

func TestEnsureRuntimeDirCreatesPrivateDir(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", base)

	if err := EnsureRuntimeDir(); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(RuntimeDir())
	if err != nil {
		t.Fatal(err)
	}
	if got := st.Mode().Perm(); got != 0o700 {
		t.Errorf("runtime dir mode = %v, want 0700", got)
	}
}

func TestEnsureRuntimeDirRefusesSharedDir(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", base)
	if err := os.MkdirAll(RuntimeDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := EnsureRuntimeDir(); err == nil {
		t.Fatal("accepted a runtime dir accessible to other users")
	}
}

// Ownership of the parent is not enough: a user-owned but world-writable
// parent lets any local user rename the runtime dir away and squat the
// socket path. Only mode bits and the sticky bit protect the entry.
func TestEnsureRuntimeDirRefusesWritableOwnedParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("mode bits are a no-op on windows")
	}
	base := t.TempDir()
	if err := os.Chmod(base, 0o777); err != nil {
		t.Skipf("cannot chmod: %v", err)
	}
	t.Setenv("XDG_RUNTIME_DIR", base)
	if err := EnsureRuntimeDir(); err == nil {
		t.Fatal("accepted a world-writable parent just because we own it")
	}
}

func TestEnsureRuntimeDirRefusesSymlink(t *testing.T) {
	base := t.TempDir()
	real := filepath.Join(base, "elsewhere")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(base, "xdg")
	if err := os.Mkdir(shared, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_RUNTIME_DIR", shared)
	// Another user who controls the parent could redirect the leaf like this.
	if err := os.Symlink(real, RuntimeDir()); err != nil {
		t.Fatal(err)
	}
	if err := EnsureRuntimeDir(); err == nil {
		t.Fatal("accepted a symlinked runtime dir")
	}
}

// A parent this user does not own is still usable when the kernel stops other
// users from renaming an entry inside it: /tmp is root-owned and world-writable
// but sticky, which is why XDG_RUNTIME_DIR=/tmp keeps working.
func TestEnsureRuntimeDirAllowsStickySharedParent(t *testing.T) {
	const base = "/tmp"
	st, err := os.Stat(base)
	if err != nil {
		t.Skipf("no %s: %v", base, err)
	}
	if ownedByUser(st) || st.Mode()&os.ModeSticky == 0 {
		t.Skipf("%s is not a sticky directory owned by another user: %v", base, st.Mode())
	}
	leaf := filepath.Join(base, "agent-mission-control")
	if fi, err := os.Lstat(leaf); err == nil {
		// An earlier run of this test may have left the leaf behind.
		entries, rerr := os.ReadDir(leaf)
		if rerr != nil || !fi.IsDir() || !ownedByUser(fi) || len(entries) > 0 {
			t.Skipf("%s already exists and is not an empty directory of ours", leaf)
		}
		if err := os.Remove(leaf); err != nil {
			t.Skipf("removing leftover %s: %v", leaf, err)
		}
	}
	t.Setenv("XDG_RUNTIME_DIR", base)

	if err := EnsureRuntimeDir(); err != nil {
		t.Fatalf("EnsureRuntimeDir() = %v, want nil", err)
	}
	t.Cleanup(func() { os.Remove(leaf) })
	if fi, err := os.Lstat(leaf); err != nil {
		t.Fatal(err)
	} else if got := fi.Mode().Perm(); got != 0o700 {
		t.Errorf("runtime dir mode = %v, want 0700", got)
	}
}

func TestReadSecretTrimsAndRefusesSharedFile(t *testing.T) {
	dir := t.TempDir()

	private := filepath.Join(dir, "private")
	if err := os.WriteFile(private, []byte("s3cret\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := ReadSecret(private)
	if err != nil {
		t.Fatal(err)
	}
	if got != "s3cret" {
		t.Errorf("ReadSecret() = %q, want %q", got, "s3cret")
	}

	shared := filepath.Join(dir, "shared")
	if err := os.WriteFile(shared, []byte("s3cret\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadSecret(shared); err == nil {
		t.Error("read a token file other users can read")
	}
}

func TestStateHonoursXDG(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", "/s")
	if got := State(); got != "/s/agent-mission-control/state.json" {
		t.Errorf("State() = %q", got)
	}
	t.Setenv("XDG_STATE_HOME", "relative") // invalid per the spec: ignored
	t.Setenv("HOME", "/h")
	if got, want := State(), stateHome("/h")+"/agent-mission-control/state.json"; got != want {
		t.Errorf("State() = %q, want %q", got, want)
	}
}
