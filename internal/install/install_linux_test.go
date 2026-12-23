//go:build linux

package install

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

// The unit, its bytes and the exact systemctl sequence Linux has always used.
func TestLinuxInstallWritesAndStartsTheUnit(t *testing.T) {
	e, ran, out := testEnv(t)
	only := map[string]bool{"daemon": true}
	if err := Install(e, "v1", Options{Only: only}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	unit := filepath.Join(e.Home, ".config/systemd/user/agent-mission-control.service")
	if got := read(t, unit); got != string(e.serviceContents()) {
		t.Errorf("unit on disk is not what install planned:\n%s", got)
	}
	if !strings.Contains(read(t, unit), "ExecStart="+e.BinPath()+" serve -discover") {
		t.Error("unit should run the installed binary")
	}
	want := "systemctl --user daemon-reload\n" +
		"systemctl --user enable agent-mission-control.service\n" +
		"systemctl --user restart agent-mission-control.service"
	if got := strings.Join(*ran, "\n"); got != want {
		t.Errorf("install commands:\n%s\nwant:\n%s", got, want)
	}

	*ran = nil
	if err := Uninstall(e, Options{}); err != nil {
		t.Fatal(err)
	}
	want = "systemctl --user disable --now agent-mission-control.service\n" +
		"systemctl --user daemon-reload"
	if got := strings.Join(*ran, "\n"); got != want {
		t.Errorf("uninstall commands:\n%s\nwant:\n%s", got, want)
	}
	if _, err := os.Stat(unit); err == nil {
		t.Error("unit left behind")
	}
}

// packagedEnv is testEnv with a distribution package installed under a
// fake root, and the running binary being the packaged one.
func packagedEnv(t *testing.T, tools ...string) (Env, *[]string, *bytes.Buffer) {
	t.Helper()
	e, ran, out := testEnv(t, tools...)
	e.Root = t.TempDir()
	e.Exe = e.sys(SystemBin)
	for p, data := range map[string]string{SystemBin: "BINARY pkg", SystemUnit: "unit", SystemGNOME + "/metadata.json": "{}"} {
		os.MkdirAll(filepath.Dir(e.sys(p)), 0o755)
		os.WriteFile(e.sys(p), []byte(data), 0o644)
	}
	e.Assets.(fstest.MapFS)["ui/gnome/metadata.json"] = &fstest.MapFile{Data: []byte("{}")}
	return e, ran, out
}

func TestPackagedInstallUsesPackagedServiceAndExtension(t *testing.T) {
	e, ran, out := packagedEnv(t, "gnome-shell")
	if !e.Packaged() {
		t.Fatal("not detected as packaged")
	}
	if err := Install(e, "v1", Options{}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, p := range []string{".local/bin/amc", ".config/systemd/user/agent-mission-control.service", ".local/share/gnome-shell/extensions/" + GNOMEUUID} {
		if _, err := os.Stat(filepath.Join(e.Home, p)); err == nil {
			t.Errorf("%s written although the package provides it", p)
		}
	}
	if !strings.Contains(strings.Join(*ran, "\n"), "systemctl --user enable agent-mission-control.service") {
		t.Errorf("packaged service not enabled: %v", *ran)
	}
	*ran = nil
	if err := Uninstall(e, Options{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(*ran, "\n"), "systemctl --user disable --now agent-mission-control.service") {
		t.Errorf("uninstall must stop the packaged service it enabled: %v", *ran)
	}
	if _, err := os.Stat(e.ManifestPath()); err == nil {
		t.Error("manifest left behind")
	}
}

// A per-user install from a release binary, followed by the package: the
// per-user binary, unit and extension would shadow the packaged ones.
func TestPackagedInstallRemovesEarlierPerUserCopies(t *testing.T) {
	e, _, out := packagedEnv(t, "gnome-shell")
	user := e
	user.Exe = filepath.Join(t.TempDir(), "amc")
	os.WriteFile(user.Exe, []byte("BINARY v1"), 0o755)
	if err := Install(user, "v1", Options{}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	unit := filepath.Join(e.Home, ".config/systemd/user/agent-mission-control.service")
	ext := filepath.Join(e.Home, ".local/share/gnome-shell/extensions", GNOMEUUID, "metadata.json")
	if read(t, unit) == "" || read(t, ext) == "" {
		t.Fatal("per-user install incomplete")
	}
	if err := Install(e, "v2", Options{}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, p := range []string{filepath.Join(e.Home, ".local/bin/amc"), unit, filepath.Dir(ext)} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("%s still shadows the package", p)
		}
	}
	if m := e.LoadManifest(); m.Files[unit] != "" || m.Files[ext] != "" {
		t.Errorf("manifest still lists removed files: %v", m.Files)
	}
}

func TestPackagedInstallKeepsAUnitItDidNotWrite(t *testing.T) {
	e, _, out := packagedEnv(t)
	unit := filepath.Join(e.Home, ".config/systemd/user/agent-mission-control.service")
	os.MkdirAll(filepath.Dir(unit), 0o755)
	os.WriteFile(unit, []byte("mine"), 0o644)
	if err := Install(e, "v1", Options{Only: map[string]bool{"daemon": true}}); err != nil {
		t.Fatal(err)
	}
	if read(t, unit) != "mine" || !strings.Contains(out.String(), "shadows package") {
		t.Errorf("must keep and warn about a foreign unit:\n%s", out)
	}
}

// A dev build run from elsewhere is not the packaged binary: it installs
// per-user copies, which deliberately override the package's.
func TestDevBinaryWithPackageInstalledIsPerUser(t *testing.T) {
	e, _, _ := packagedEnv(t)
	e.Exe = filepath.Join(t.TempDir(), "amc")
	os.WriteFile(e.Exe, []byte("BINARY dev"), 0o755)
	if e.Packaged() {
		t.Fatal("a binary outside /usr/bin is not the packaged one")
	}
}

func TestPackagedUnitMatchesInstaller(t *testing.T) {
	b, err := os.ReadFile("../../packaging/systemd/agent-mission-control.service")
	if err != nil {
		t.Fatal(err)
	}
	body := regexp.MustCompile(`\A(#.*\n)*`).ReplaceAllString(string(b), "")
	if body != UnitBody(SystemBin) {
		t.Errorf("packaging/systemd unit drifted from install.UnitBody:\n%s", body)
	}
}

// withShare adds the package's copies of the per-user integrations.
func withShare(t *testing.T, e Env) {
	t.Helper()
	for p, data := range map[string]string{
		"opencode/agent-mission-control-bridge.js": "bridge pkg",
		"claude-code/hooks/hooks.json":             "{}",
		"omarchy/Widget.qml":                       "Item {}",
	} {
		p = e.sys(filepath.Join(SystemShare, p))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(data), 0o644)
	}
}

var packagedLinks = map[string]string{
	".config/opencode/plugins/agent-mission-control-bridge.js": "opencode/agent-mission-control-bridge.js",
	".claude/skills/agent-mission-control":                     "claude-code",
	".config/omarchy/plugins/agent-mission-control":            "omarchy",
}

func checkLinks(t *testing.T, e Env) {
	t.Helper()
	for p, share := range packagedLinks {
		got, err := os.Readlink(filepath.Join(e.Home, p))
		if want := e.sys(filepath.Join(SystemShare, share)); err != nil || got != want {
			t.Errorf("%s: link %q (%v), want %q", p, got, err, want)
		}
	}
}

func TestPackagedIntegrationsAreLinkedToThePackage(t *testing.T) {
	e, ran, out := packagedEnv(t, "opencode", "claude", "omarchy-shell")
	withShare(t, e)
	if err := Install(e, "v1", Options{}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	checkLinks(t, e)
	if !strings.Contains(strings.Join(*ran, "\n"), "omarchy-shell -q shell rescanPlugins") {
		t.Errorf("omarchy not rescanned: %v", *ran)
	}

	out.Reset()
	if err := Install(e, "v2", Options{}); err != nil || !strings.Contains(out.String(), "linked ") || strings.Contains(out.String(), "remove") {
		t.Errorf("reinstall should find the links in place: %v\n%s", err, out)
	}

	if err := Uninstall(e, Options{}); err != nil {
		t.Fatal(err)
	}
	for p := range packagedLinks {
		if _, err := os.Lstat(filepath.Join(e.Home, p)); err == nil {
			t.Errorf("%s left behind", p)
		}
	}
	if read(t, e.sys(SystemShare+"/omarchy/Widget.qml")) != "Item {}" {
		t.Error("uninstall must not touch the package's files")
	}
	if _, err := os.Stat(e.ManifestPath()); err == nil {
		t.Error("manifest left behind")
	}
}

// Copies from a per-user install (release binary) become links once the
// package is installed.
func TestPackagedInstallReplacesPerUserCopiesWithLinks(t *testing.T) {
	e, _, out := packagedEnv(t, "opencode", "claude", "omarchy-shell")
	withShare(t, e)
	user := e
	user.Exe = filepath.Join(t.TempDir(), "amc")
	os.WriteFile(user.Exe, []byte("BINARY v1"), 0o755)
	if err := Install(user, "v1", Options{}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if read(t, filepath.Join(e.Home, ".config/omarchy/plugins/agent-mission-control/Widget.qml")) == "" {
		t.Fatal("per-user install incomplete")
	}
	out.Reset()
	if err := Install(e, "v2", Options{}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	checkLinks(t, e)
	if m := e.LoadManifest(); len(m.Links) != 3 {
		t.Errorf("manifest links: %v", m.Links)
	}
}

func TestPackagedLinkRefusesToReplaceFilesItDidNotWrite(t *testing.T) {
	e, _, out := packagedEnv(t, "omarchy-shell")
	withShare(t, e)
	dir := filepath.Join(e.Home, ".config/omarchy/plugins/agent-mission-control")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "Widget.qml"), []byte("mine"), 0o644)
	only := map[string]bool{"omarchy": true}
	if err := Install(e, "v1", Options{Only: only}); err == nil {
		t.Fatalf("must refuse to replace a directory with someone else's files:\n%s", out)
	}
	if read(t, filepath.Join(dir, "Widget.qml")) != "mine" {
		t.Error("foreign file changed")
	}
	if err := Install(e, "v1", Options{Only: only, Force: true}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got, _ := os.Readlink(dir); got != e.sys(SystemShare+"/omarchy") {
		t.Errorf("--force should link it, got %q", got)
	}
}

// A development symlink at the integration's path stays.
func TestPackagedLinkLeavesADevSymlinkAlone(t *testing.T) {
	e, _, out := packagedEnv(t, "omarchy-shell")
	withShare(t, e)
	checkout := t.TempDir()
	dir := filepath.Join(e.Home, ".config/omarchy/plugins/agent-mission-control")
	os.MkdirAll(filepath.Dir(dir), 0o755)
	os.Symlink(checkout, dir)
	if err := Install(e, "v1", Options{Only: map[string]bool{"omarchy": true}}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got, _ := os.Readlink(dir); got != checkout {
		t.Errorf("dev symlink replaced: %q", got)
	}
	if err := Uninstall(e, Options{}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.Readlink(dir); got != checkout {
		t.Errorf("uninstall removed the dev symlink")
	}
}
