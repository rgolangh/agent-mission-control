// state.go classifies what is on disk against the manifest install wrote.

package install

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Manifest records what install wrote, so reinstall and uninstall only touch
// files that are ours and unchanged.
type Manifest struct {
	Version string            `json:"version"`
	Files   map[string]string `json:"files"` // path -> sha256 of what we wrote
	// PackagedService is set when install enabled the packaged service
	// (SystemUnit) rather than writing its own, so uninstall stops it.
	PackagedService bool `json:"packaged_service,omitempty"`
	// Links are the symlinks install made into SystemShare: path -> target.
	Links map[string]string `json:"links,omitempty"`
}

func (e Env) LoadManifest() Manifest {
	m := Manifest{Files: map[string]string{}, Links: map[string]string{}}
	if b, err := os.ReadFile(e.ManifestPath()); err == nil {
		_ = json.Unmarshal(b, &m)
		if m.Files == nil {
			m.Files = map[string]string{}
		}
	}
	if m.Links == nil {
		m.Links = map[string]string{}
	}
	return m
}

func (e Env) saveManifest(m Manifest) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(e.ManifestPath(), append(b, '\n'), 0o644)
}

// FileState is what is on disk at a planned path, relative to the manifest.
type FileState int

const (
	Missing  FileState = iota // nothing there
	UpToDate                  // identical to what we would write
	Ours                      // we wrote it, unchanged since; differs from the new version
	Modified                  // we wrote it, someone changed it
	Foreign                   // not written by us
	Symlink                   // a symlink (dev setup): never touched
)

func (s FileState) String() string {
	return [...]string{"new", "up to date", "update", "modified locally", "not ours", "symlink (left alone)"}[s]
}

// State classifies path against the manifest and the new content. A path
// that is a symlink, or lies under a symlinked directory below the home
// directory (a dev setup linking a plugin directory into a checkout), is
// Symlink: writing there would modify the checkout.
func State(home string, m Manifest, path string, data []byte) FileState {
	if underSymlink(home, path) {
		return Symlink
	}
	st, err := os.Lstat(path)
	if err != nil {
		return Missing
	}
	if st.Mode()&fs.ModeSymlink != 0 {
		return Symlink
	}
	cur, err := os.ReadFile(path)
	if err != nil {
		return Foreign
	}
	if bytes.Equal(cur, data) {
		return UpToDate
	}
	want, ok := m.Files[path]
	switch {
	case !ok:
		return Foreign
	case want == sum(cur):
		return Ours
	default:
		return Modified
	}
}

// LinkState is what is at a Link's path.
type LinkState int

const (
	LinkMissing  LinkState = iota // nothing there (or only our superseded copy): link it
	LinkUpToDate                  // already a symlink to the target
	LinkOther                     // a symlink elsewhere (a development setup): left alone
	LinkBlocked                   // a real file or directory that is not (only) our copy
)

func (s LinkState) String() string {
	return [...]string{"link", "linked", "symlink (left alone)", "not ours: shadows package"}[s]
}

// LinkStatus classifies l. A directory or file that consists only of the
// superseded copy install wrote earlier (ours and unchanged) counts as
// missing: install removes it first.
func LinkStatus(e Env, m Manifest, c Component) LinkState {
	l := c.Link
	if underSymlink(e.Home, filepath.Dir(l.Path)) {
		return LinkOther
	}
	st, err := os.Lstat(l.Path)
	switch {
	case err != nil:
		return LinkMissing
	case st.Mode()&fs.ModeSymlink != 0:
		if t, _ := os.Readlink(l.Path); t == l.Target {
			return LinkUpToDate
		}
		return LinkOther
	}
	ok := map[string]bool{}
	for _, p := range c.Supersede {
		if s := superseded(e, m, p); s == UpToDate {
			ok[p] = true
		}
	}
	if !st.IsDir() {
		if ok[l.Path] {
			return LinkMissing
		}
		return LinkBlocked
	}
	blocked := false
	_ = filepath.WalkDir(l.Path, func(p string, d fs.DirEntry, err error) error {
		if err != nil || (!d.IsDir() && !ok[p]) {
			blocked = true
			return filepath.SkipAll
		}
		return nil
	})
	if blocked {
		return LinkBlocked
	}
	return LinkMissing
}

// underSymlink reports whether path, or a directory between it and the
// home directory, is a symlink. The home directory's direct children
// (~/.config, ~/.claude, ~/.local) are exempt: dotfile managers often link
// those, and writing through them is what the user intends.
func underSymlink(home, path string) bool {
	rel, err := filepath.Rel(home, path)
	if err != nil || strings.HasPrefix(rel, "..") {
		return isSymlink(path)
	}
	parts := strings.Split(rel, string(filepath.Separator))
	for n := len(parts); n >= 2; n-- {
		if isSymlink(filepath.Join(append([]string{home}, parts[:n]...)...)) {
			return true
		}
	}
	return false
}

func isSymlink(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.Mode()&fs.ModeSymlink != 0
}

// superseded classifies a per-user file a package now replaces: UpToDate if
// it is exactly what install wrote (so it may go), Foreign or Modified if
// someone else's, Missing or Symlink if there is nothing to do.
func superseded(e Env, m Manifest, p string) FileState {
	if underSymlink(e.Home, p) {
		return Symlink
	}
	cur, err := os.ReadFile(p)
	if err != nil {
		return Missing
	}
	want, ok := m.Files[p]
	switch {
	case !ok:
		return Foreign
	case want == sum(cur):
		return UpToDate
	default:
		return Modified
	}
}

func writeAtomic(p string, data []byte, mode fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".mc-tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		return err
	}
	if err := os.Chmod(tmp, mode); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, p)
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
