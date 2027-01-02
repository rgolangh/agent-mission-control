package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallOmpComponent(t *testing.T) {
	e, ran, out := testEnv(t, "omp")
	comp, err := Plan(e)
	if err != nil {
		t.Fatal(err)
	}
	var c Component
	for _, x := range comp {
		if x.Name == "omp" {
			c = x
		}
	}
	if !c.Detected {
		t.Fatalf("omp on PATH must be detected: %+v", c)
	}
	stage := filepath.Join(e.Home, ".local", "share", "agent-mission-control", "omp")
	var wantCmd []string
	for _, cmd := range c.Post {
		if cmd[0] == "omp" {
			wantCmd = cmd
		}
	}
	if len(wantCmd) != 4 || wantCmd[1] != "plugin" || wantCmd[2] != "link" {
		t.Fatalf("Post must run `omp plugin link <staging dir>`, got %v", c.Post)
	}
	if wantCmd[3] != stage {
		t.Errorf("link target = %q, want %q", wantCmd[3], stage)
	}
	if len(c.Files) != 2 {
		t.Errorf("staged files = %d, want package.json + amc.mjs", len(c.Files))
	}
	for _, f := range c.Files {
		if !strings.HasPrefix(f.Path, stage) {
			t.Errorf("file %s outside staging dir %s", f.Path, stage)
		}
	}

	if err := Install(e, "v1", Options{Only: map[string]bool{"omp": true}}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got := read(t, filepath.Join(stage, "amc.mjs")); !strings.Contains(got, "hooks/omp") {
		t.Errorf("amc.mjs not staged: %q", got[:min(80, len(got))])
	}
	joined := strings.Join(*ran, "\n")
	if !strings.Contains(joined, "omp plugin link "+stage) {
		t.Errorf("install must run omp plugin link, ran: %v", *ran)
	}
	if strings.Contains(joined, "omp plugin uninstall") {
		t.Error("install must not uninstall")
	}
}

func TestOmpNotDetected(t *testing.T) {
	e, _, out := testEnv(t) // no omp on PATH
	comp, err := Plan(e)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range comp {
		if c.Name != "omp" {
			continue
		}
		if c.Detected {
			t.Errorf("omp must not be detected without the binary: %+v", c)
		}
	}
	if err := Install(e, "v1", Options{Only: map[string]bool{"omp": true}}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(e.Home, ".local", "share", "agent-mission-control", "omp")); err == nil {
		t.Error("nothing may be staged when omp is absent")
	}
}

func TestUninstallOmpComponent(t *testing.T) {
	e, ran, out := testEnv(t, "omp")
	if err := Install(e, "v1", Options{Only: map[string]bool{"omp": true}}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	*ran = nil
	if err := Uninstall(e, Options{}); err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(*ran, "\n")
	if !strings.Contains(joined, "omp plugin uninstall agent-mission-control") {
		t.Errorf("uninstall must run omp plugin uninstall, ran: %v", *ran)
	}
	if _, err := os.Stat(filepath.Join(e.Home, ".local", "share", "agent-mission-control", "omp")); err == nil {
		t.Error("staged files must be removed")
	}
}

// pi gets the same extension, staged in a dir named "pi" (how the extension
// tells the agents apart) and registered with `pi install`; uninstall runs
// `pi remove` on it.
func TestInstallAndUninstallPiComponent(t *testing.T) {
	e, ran, out := testEnv(t, "pi")
	if err := Install(e, "v1", Options{Only: map[string]bool{"pi": true}}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	stage := filepath.Join(e.Home, ".local", "share", "agent-mission-control", "pi")
	if got := read(t, filepath.Join(stage, "amc.mjs")); !strings.Contains(got, "amc extension") {
		t.Errorf("amc.mjs not staged for pi: %q", got)
	}
	if joined := strings.Join(*ran, "\n"); !strings.Contains(joined, "pi install "+stage) || strings.Contains(joined, "omp ") {
		t.Errorf("install must run only `pi install %s`, ran: %v", stage, *ran)
	}
	*ran = nil
	if err := Uninstall(e, Options{}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if joined := strings.Join(*ran, "\n"); !strings.Contains(joined, "pi remove "+stage) {
		t.Errorf("uninstall must run `pi remove %s`, ran: %v", stage, *ran)
	}
	if _, err := os.Stat(stage); err == nil {
		t.Error("uninstall must remove the staged extension")
	}
}
