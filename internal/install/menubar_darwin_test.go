//go:build darwin

package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// bundleSource is where the release tarball (and `make install`) puts the app:
// next to the amc that installs it.
func bundleSource(e Env) string {
	return filepath.Join(filepath.Dir(e.Exe), MenubarName)
}

// bundleDest is where install puts it: the user's own Applications directory,
// which is also where SMAppService accepts a login item from.
func bundleDest(e Env) string {
	return filepath.Join(e.Home, "Applications", MenubarName)
}

// writeBundle writes a minimal, believable app bundle: the plist, the
// executable (0755, as build.sh signs it) and the signature's resources.
func writeBundle(t *testing.T, root, info string) string {
	t.Helper()
	files := map[string]string{
		"Contents/Info.plist":                   info,
		"Contents/MacOS/AgentMissionControl":    "#!/bin/sh\nexit 0\n",
		"Contents/_CodeSignature/CodeResources": "<plist/>\n",
	}
	for rel, body := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	exe := filepath.Join(root, "Contents/MacOS/AgentMissionControl")
	if err := os.Chmod(exe, 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func plan(t *testing.T, e Env) []Component {
	t.Helper()
	comps, err := Plan(e)
	if err != nil {
		t.Fatal(err)
	}
	return comps
}

func component(t *testing.T, comps []Component, name string) Component {
	t.Helper()
	for _, c := range comps {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no %q component in %v", name, comps)
	return Component{}
}

func installMenubar(e Env, opt Options) error {
	opt.Only = map[string]bool{"menubar": true}
	return Install(e, "v1", opt)
}

func TestDarwinPlanHasTheMenubarComponent(t *testing.T) {
	clearEnv(t)
	e, _, _ := testEnv(t)
	if c := component(t, plan(t, e), "menubar"); c.Name != "menubar" {
		t.Fatalf("got %+v", c)
	}
}

func TestMenubarInstallCopiesTheBundle(t *testing.T) {
	clearEnv(t)
	e, ran, out := testEnv(t)
	src := writeBundle(t, bundleSource(e), "<plist>v1</plist>")
	if err := installMenubar(e, Options{}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	dest := bundleDest(e)
	for _, rel := range []string{
		"Contents/Info.plist",
		"Contents/MacOS/AgentMissionControl",
		"Contents/_CodeSignature/CodeResources",
	} {
		if got, want := read(t, filepath.Join(dest, rel)), read(t, filepath.Join(src, rel)); got != want {
			t.Errorf("%s: installed %q, source has %q", rel, got, want)
		}
	}
	exe := filepath.Join(dest, "Contents/MacOS/AgentMissionControl")
	if st, err := os.Stat(exe); err != nil || st.Mode().Perm() != 0o755 {
		t.Errorf("the executable must keep its mode: %v, %v", st, err)
	}
	if st, err := os.Stat(filepath.Join(dest, "Contents/Info.plist")); err != nil || st.Mode().Perm() != 0o644 {
		t.Errorf("the plist must keep its mode: %v, %v", st, err)
	}
	m := e.LoadManifest()
	for _, rel := range []string{"Contents/Info.plist", "Contents/MacOS/AgentMissionControl"} {
		if _, ok := m.Files[filepath.Join(dest, rel)]; !ok {
			t.Errorf("the manifest does not record %s: %v", rel, m.Files)
		}
	}
	// Opening the app changes what the user sees; it waits for --enable.
	if len(*ran) != 0 {
		t.Errorf("install ran %v without --enable", *ran)
	}
	if !strings.Contains(out.String(), "to enable menubar: open "+dest) {
		t.Errorf("install must print how to open the app:\n%s", out)
	}
}

func TestMenubarEnableOpensTheInstalledApp(t *testing.T) {
	clearEnv(t)
	e, ran, out := testEnv(t)
	writeBundle(t, bundleSource(e), "<plist>v1</plist>")
	if err := installMenubar(e, Options{Enable: true}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := "open " + bundleDest(e); len(*ran) != 1 || (*ran)[0] != want {
		t.Errorf("--enable must open the installed app: ran %v, want %q", *ran, want)
	}
}

// A newer build drops files (themes, helpers). Leaving them in place would
// break the signature, which covers exactly the files the build shipped.
func TestMenubarUpgradeRemovesFilesTheNewBuildDrops(t *testing.T) {
	clearEnv(t)
	e, _, out := testEnv(t)
	root := bundleSource(e)
	writeBundle(t, root, "<plist>v1</plist>")
	old := filepath.Join(root, "Contents/Resources/old-theme.json")
	os.MkdirAll(filepath.Dir(old), 0o755)
	if err := os.WriteFile(old, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := installMenubar(e, Options{}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	dropped := filepath.Join(bundleDest(e), "Contents/Resources/old-theme.json")
	if _, err := os.Stat(dropped); err != nil {
		t.Fatalf("the old file was not installed: %v", err)
	}

	if err := os.Remove(old); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := installMenubar(e, Options{}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, err := os.Stat(dropped); !os.IsNotExist(err) {
		t.Errorf("a file the new build does not ship must be removed: %v", err)
	}
	if _, ok := e.LoadManifest().Files[dropped]; ok {
		t.Error("the manifest still lists the removed file")
	}
}

func TestMenubarWithoutASourceBundleIsOnlyANote(t *testing.T) {
	clearEnv(t)
	e, _, out := testEnv(t)
	c := component(t, plan(t, e), "menubar")
	if c.Detected {
		t.Error("there is no bundle next to amc: the component must not be detected")
	}
	for _, want := range []string{MenubarName, "make macos-app", "release tarball"} {
		if !strings.Contains(c.Why, want) || !strings.Contains(c.Skip, want) {
			t.Errorf("Why/Skip must say %q: %q / %q", want, c.Why, c.Skip)
		}
	}
	if err := Install(e, "v1", Options{}); err != nil {
		t.Fatalf("a missing app bundle must not fail install: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(e.Home, "Applications")); err == nil {
		t.Error("install wrote ~/Applications without a bundle to install")
	}
	if !strings.Contains(out.String(), "menubar") || !strings.Contains(out.String(), "make macos-app") {
		t.Errorf("install must say why the app was skipped:\n%s", out)
	}
}

func TestMenubarReportsTheInstalledCopyWithoutASource(t *testing.T) {
	clearEnv(t)
	const why = "installed copy; no bundle next to amc to compare against"

	// Installed earlier, the tarball is gone: doctor must still see the app.
	e, _, _ := testEnv(t)
	writeBundle(t, bundleDest(e), "<plist>v1</plist>")
	c := component(t, plan(t, e), "menubar")
	if !strings.Contains(c.Why, why) || !strings.Contains(c.Skip, why) {
		t.Errorf("want %q, got Why %q / Skip %q", why, c.Why, c.Skip)
	}

	// Or install's manifest remembers the bundle after the copy is gone.
	e2, _, _ := testEnv(t)
	m := e2.LoadManifest()
	m.Files[filepath.Join(bundleDest(e2), "Contents/Info.plist")] = "sum"
	if err := e2.saveManifest(m); err != nil {
		t.Fatal(err)
	}
	if c := component(t, plan(t, e2), "menubar"); !strings.Contains(c.Why, why) {
		t.Errorf("the manifest must keep the app reported: %q", c.Why)
	}
}

func TestMenubarUninstallRemovesTheAppButKeepsApplications(t *testing.T) {
	clearEnv(t)
	e, _, out := testEnv(t)
	writeBundle(t, bundleSource(e), "<plist>v1</plist>")
	if err := installMenubar(e, Options{}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	out.Reset()
	if err := Uninstall(e, Options{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(bundleDest(e)); !os.IsNotExist(err) {
		t.Errorf("the app bundle must be removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(e.Home, "Applications")); err != nil {
		t.Errorf("~/Applications is the user's directory and must survive: %v", err)
	}
	// The login item is macOS's, not install's: say so before deleting.
	if !strings.Contains(out.String(), "Launch at login") {
		t.Errorf("uninstall must mention Launch at login:\n%s", out)
	}
}

// A bundle with a symlink could point anywhere; install copies real files
// only, so a link is an error rather than followed or skipped.
func TestMenubarRejectsASymlinkInTheBundle(t *testing.T) {
	clearEnv(t)
	e, _, _ := testEnv(t)
	src := writeBundle(t, bundleSource(e), "<plist>v1</plist>")
	res := filepath.Join(src, "Contents", "Resources")
	if err := os.MkdirAll(res, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc/passwd", filepath.Join(res, "passwd")); err != nil {
		t.Fatal(err)
	}
	err := installMenubar(e, Options{})
	if err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("a symlink in the bundle must fail the plan: %v", err)
	}
	if _, err := os.Stat(bundleDest(e)); err == nil {
		t.Error("a failed plan must write nothing")
	}
}

// A copy the user dragged into ~/Applications first is theirs until --force.
func TestMenubarRefusesAForeignCopyInApplications(t *testing.T) {
	clearEnv(t)
	e, _, _ := testEnv(t)
	plist := filepath.Join(bundleDest(e), "Contents/Info.plist")
	os.MkdirAll(filepath.Dir(plist), 0o755)
	if err := os.WriteFile(plist, []byte("the user's own copy"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeBundle(t, bundleSource(e), "<plist>v1</plist>")
	if err := installMenubar(e, Options{}); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Fatalf("a foreign copy must block install: %v", err)
	}
	if read(t, plist) != "the user's own copy" {
		t.Fatal("a refused install must change nothing")
	}
	if err := installMenubar(e, Options{Force: true}); err != nil {
		t.Fatal(err)
	}
	if read(t, plist) != "<plist>v1</plist>" {
		t.Errorf("--force must replace the foreign copy: %q", read(t, plist))
	}
}
