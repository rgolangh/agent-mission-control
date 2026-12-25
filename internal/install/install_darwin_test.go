//go:build darwin

package install

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func launchAgentPath(e Env) string {
	return filepath.Join(e.Home, "Library", "LaunchAgents", LaunchdLabel+".plist")
}

// clearEnv makes the environment-dependent assertions independent of how
// the developer's shell happens to be set up.
func clearEnv(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_RUNTIME_DIR", "")
	t.Setenv("CODEX_HOME", "")
}

func TestDarwinInstallWritesLaunchAgent(t *testing.T) {
	clearEnv(t)
	e, ran, out := testEnv(t)
	if err := Install(e, "v1", Options{Only: map[string]bool{"daemon": true}}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	p := launchAgentPath(e)
	if got := read(t, p); got != string(e.serviceContents()) {
		t.Errorf("plist on disk is not what install planned:\n%s", got)
	}

	keys, values := plistXML(t, []byte(read(t, p)))
	for _, k := range []string{"RunAtLoad", "KeepAlive", "SuccessfulExit", "ThrottleInterval"} {
		if !hasStr(keys, k) {
			t.Errorf("no %q key:\n%s", k, read(t, p))
		}
	}
	log := filepath.Join(e.Home, "Library", "Logs", "agent-mission-control.log")
	for _, v := range []string{e.BinPath(), "serve", "-discover", log, "3"} {
		if !hasStr(values, v) {
			t.Errorf("no %q value:\n%s", v, read(t, p))
		}
	}
	if !filepath.IsAbs(e.BinPath()) || !filepath.IsAbs(log) {
		t.Fatalf("paths in the plist must be absolute: %s, %s", e.BinPath(), log)
	}
	if hasStr(keys, "EnvironmentVariables") {
		t.Errorf("nothing is set in the environment, so nothing may be baked in:\n%s", read(t, p))
	}

	if len(*ran) != 1 {
		t.Fatalf("want exactly the one launchctl Post script, got %v", *ran)
	}
	if !strings.HasPrefix((*ran)[0], "/bin/sh -c ") {
		t.Errorf("Post must be a shell script, got %q", (*ran)[0])
	}
	script := strings.Join(*ran, "\n")
	for _, want := range []string{"launchctl bootout", "mkdir -p \"$HOME/Library/Logs\"",
		"launchctl enable", "launchctl bootstrap", p} {
		if !strings.Contains(script, want) {
			t.Errorf("Post script lacks %q: %v", want, *ran)
		}
	}
	if strings.Contains(script, "systemctl") {
		t.Errorf("systemctl on macOS: %v", *ran)
	}
}

// fakeLaunchctl puts a script named launchctl at the front of PATH: it fails
// the first failures bootstrap calls, then succeeds. It returns the file that
// counts them.
func fakeLaunchctl(t *testing.T, failures int) string {
	t.Helper()
	dir := t.TempDir()
	count := filepath.Join(dir, "bootstrap-calls")
	script := "#!/bin/sh\n" +
		"[ \"$1\" = bootstrap ] || exit 0\n" +
		"n=$(cat " + count + " 2>/dev/null || echo 0)\n" +
		"n=$((n + 1))\n" +
		"echo $n > " + count + "\n" +
		"if [ \"$n\" -le " + strconv.Itoa(failures) + " ]; then\n" +
		"  echo 'Bootstrap failed: 5: Input/output error' >&2\n" +
		"  exit 5\n" +
		"fi\n" +
		"exit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "launchctl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return count
}

func countCalls(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return n
}

// The retry loop is the riskiest part of installing the LaunchAgent, so run
// the Post script for real against a fake launchctl instead of matching its
// text: it must retry, give up at eleven attempts with the last one showing
// launchd's own message, and exit non-zero then.
func TestDarwinPostScriptRetriesBootstrap(t *testing.T) {
	clearEnv(t)
	for _, tt := range []struct {
		name      string
		failures  int
		wantCalls int
		wantErr   bool
	}{
		{"succeeds on the fourth attempt", 3, 4, false},
		{"gives up after eleven", 99, 11, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e, _, _ := testEnv(t)
			t.Setenv("HOME", e.Home)
			count := fakeLaunchctl(t, tt.failures)
			cmds := e.servicePost()
			if len(cmds) != 1 {
				t.Fatalf("Post = %v, want exactly one script", cmds)
			}
			cmd := exec.Command(cmds[0][0], cmds[0][1:]...)
			out, err := cmd.CombinedOutput()

			if got := countCalls(t, count); got != tt.wantCalls {
				t.Errorf("bootstrap attempts = %d, want %d\n%s", got, tt.wantCalls, out)
			}
			if !tt.wantErr {
				if err != nil {
					t.Fatalf("Post failed: %v\n%s", err, out)
				}
				return
			}
			if err == nil {
				t.Fatalf("Post succeeded, want a failure\n%s", out)
			}
			// Every retry hides launchd's stderr, so the message a user sees
			// is the last attempt's, and it appears exactly once.
			if got := strings.Count(string(out), "Bootstrap failed"); got != 1 {
				t.Errorf("launchd's message appeared %d times, want once:\n%s", got, out)
			}
		})
	}
}

func TestDarwinInstallBakesServiceEnvironment(t *testing.T) {
	clearEnv(t)
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/501")
	t.Setenv("CODEX_HOME", "/Users/a/.codex")
	e, _, out := testEnv(t)
	if err := Install(e, "v1", Options{Only: map[string]bool{"daemon": true}}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	keys, values := plistXML(t, []byte(read(t, launchAgentPath(e))))
	if !hasStr(keys, "EnvironmentVariables") {
		t.Fatalf("a LaunchAgent inherits no shell environment; XDG_RUNTIME_DIR must be baked in:\n%s", read(t, launchAgentPath(e)))
	}
	for _, k := range []string{"XDG_RUNTIME_DIR", "CODEX_HOME"} {
		if !hasStr(keys, k) {
			t.Errorf("no %q environment key:\n%s", k, read(t, launchAgentPath(e)))
		}
	}
	for _, v := range []string{"/run/user/501", "/Users/a/.codex"} {
		if !hasStr(values, v) {
			t.Errorf("no %q value:\n%s", v, read(t, launchAgentPath(e)))
		}
	}

	// An empty variable is unset: baking it in would point the daemon at an
	// empty directory instead of letting the platform fallback apply.
	t.Setenv("CODEX_HOME", "")
	e2, _, out2 := testEnv(t)
	if err := Install(e2, "v1", Options{Only: map[string]bool{"daemon": true}}); err != nil {
		t.Fatalf("%v\n%s", err, out2)
	}
	keys, _ = plistXML(t, []byte(read(t, launchAgentPath(e2))))
	if hasStr(keys, "CODEX_HOME") {
		t.Errorf("an empty CODEX_HOME must not be baked in:\n%s", read(t, launchAgentPath(e2)))
	}
	if !hasStr(keys, "XDG_RUNTIME_DIR") {
		t.Errorf("XDG_RUNTIME_DIR is still set and must be baked in")
	}
}

func TestDarwinUninstallStopsJobAndRemovesPlist(t *testing.T) {
	clearEnv(t)
	e, ran, out := testEnv(t)
	if err := Install(e, "v1", Options{Only: map[string]bool{"daemon": true}}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	*ran = nil
	if err := Uninstall(e, Options{}); err != nil {
		t.Fatal(err)
	}
	target := `launchctl bootout "gui/` + strconv.Itoa(os.Getuid()) + "/" + LaunchdLabel + `"`
	if len(*ran) != 1 || !strings.Contains((*ran)[0], target) || !strings.HasPrefix((*ran)[0], "/bin/sh -c ") {
		t.Errorf("uninstall must boot the job out, and only that: %v", *ran)
	}
	if _, err := os.Stat(launchAgentPath(e)); err == nil {
		t.Error("plist left behind")
	}
	if _, err := os.Stat(e.ManifestPath()); err == nil {
		t.Error("manifest left behind")
	}
}

func TestDarwinKeepsAModifiedPlistUnlessForced(t *testing.T) {
	clearEnv(t)
	e, _, out := testEnv(t)
	if err := Install(e, "v1", Options{Only: map[string]bool{"daemon": true}}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	p := launchAgentPath(e)
	os.WriteFile(p, []byte("my own job"), 0o644)
	if err := Install(e, "v1", Options{Only: map[string]bool{"daemon": true}}); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Fatalf("a modified plist must block reinstall: %v", err)
	}
	if err := Uninstall(e, Options{}); err != nil {
		t.Fatal(err)
	}
	if read(t, p) != "my own job" {
		t.Fatal("uninstall must keep a plist it did not write")
	}
	if err := Uninstall(e, Options{Force: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err == nil {
		t.Error("--force must remove it")
	}
}

func TestDarwinDryRunWritesNoLaunchAgent(t *testing.T) {
	clearEnv(t)
	e, ran, out := testEnv(t)
	if err := Install(e, "v1", Options{DryRun: true, Only: map[string]bool{"daemon": true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(launchAgentPath(e)); err == nil {
		t.Error("dry run wrote the plist")
	}
	if len(*ran) != 0 {
		t.Errorf("dry run ran %v", *ran)
	}
	for _, want := range []string{"Library/LaunchAgents/" + LaunchdLabel + ".plist", "launchctl"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("dry run must show %q:\n%s", want, out)
		}
	}
	if strings.Contains(out.String(), "systemctl") {
		t.Errorf("systemctl on macOS:\n%s", out)
	}
}
