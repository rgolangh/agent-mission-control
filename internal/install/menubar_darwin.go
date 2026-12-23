//go:build darwin

// menubar_darwin.go: the menu-bar app, installed from the bundle that ships
// next to amc into the user's ~/Applications.

package install

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// MenubarName is the app bundle's name: what `open` takes and what the user
// sees in ~/Applications.
const MenubarName = "Agent Mission Control.app"

// menubarDestination is where the app lives. ~/Applications is the user's own
// directory, and the place SMAppService.mainApp accepts a login item from.
func (e Env) menubarDestination() string { return filepath.Join(e.Home, "Applications", MenubarName) }

// menubarSource is the bundle the release tarball ships and `make install`
// stages: next to the amc that is running.
func (e Env) menubarSource() string {
	if e.Exe == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(e.Exe), MenubarName)
}

// menubarComponent reports the menu-bar app; found is false on a platform
// without one. The bundle is copied file by file rather than as a directory:
// the manifest then knows every file, so an upgrade can drop the ones a new
// build no longer ships (a stale file breaks the signature check) and
// uninstall removes exactly what install wrote.
func menubarComponent(e Env) (c Component, found bool, err error) {
	dest := e.menubarDestination()
	c = Component{Name: "menubar"}
	why := "Agent Mission Control.app not found next to amc (build it with make macos-app, or use the release tarball)"
	if src := e.menubarSource(); src != "" && exists(filepath.Join(src, "Contents", "Info.plist")) {
		c.Detected = true
		c.Why = MenubarName + " found next to amc"
		if c.Files, err = bundleFiles(src, dest); err != nil {
			return Component{}, true, fmt.Errorf("reading %s: %w", src, err)
		}
		c.Supersede = droppedBundleFiles(e, dest, c.Files)
		c.Enable = [][]string{{"open", dest}}
		return c, true, nil
	}
	// Nothing to install from. The app may still be installed (the tarball is
	// gone after the first install), so doctor reports what is there instead
	// of hiding the component. Either way there is nothing to do, even when
	// selected: the reason goes in Skip, which is printed as a note.
	if exists(filepath.Join(dest, "Contents", "Info.plist")) || manifestUnder(e, dest) {
		why = "installed copy; no bundle next to amc to compare against"
	}
	c.Why, c.Skip = why, why
	return c, true, nil
}

// bundleFiles maps every file in the source bundle to its place under dest,
// keeping the permission bits: the executable's mode is part of what
// build.sh signs.
func bundleFiles(src, dest string) ([]File, error) {
	var out []File
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		st, err := d.Info()
		if err != nil {
			return err
		}
		if !st.Mode().IsRegular() {
			return fmt.Errorf("%s: symlink in the app bundle (install copies real files only)", p)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		out = append(out, File{filepath.Join(dest, rel), data, st.Mode().Perm()})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, err
}

// droppedBundleFiles lists files install put in the bundle earlier that this
// build does not ship. They are ours and unchanged, so apply removes them;
// leaving them would make codesign --verify --strict fail on the new app.
func droppedBundleFiles(e Env, dest string, files []File) []string {
	keep := make(map[string]bool, len(files))
	for _, f := range files {
		keep[f.Path] = true
	}
	prefix := dest + string(filepath.Separator)
	var dropped []string
	for p := range e.LoadManifest().Files {
		if strings.HasPrefix(p, prefix) && !keep[p] {
			dropped = append(dropped, p)
		}
	}
	sort.Strings(dropped)
	return dropped
}

// manifestUnder reports whether install wrote files under dir.
func manifestUnder(e Env, dir string) bool {
	prefix := dir + string(filepath.Separator)
	for p := range e.LoadManifest().Files {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

// menubarUninstallNote is shown before the bundle is deleted: the login item
// and the running app both point at the files about to go.
func menubarUninstallNote(e Env, m Manifest) string {
	if !manifestUnder(e, e.menubarDestination()) {
		return ""
	}
	return "quit Agent Mission Control and switch off Launch at login in its menu first: this removes the app that login item starts"
}
