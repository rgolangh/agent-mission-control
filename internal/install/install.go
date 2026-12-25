// Package install puts agent-mission-control and its integrations in place for one
// user: the binary, a user service (systemd on Linux, a launchd LaunchAgent on
// macOS), the OpenCode bridge plugin, the Claude Code hooks plugin, and the
// desktop UI it detects (omarchy-shell widget, GNOME Shell extension, the
// macOS menu-bar app).
// Everything comes from the files embedded in the binary, so the integrations
// always match the installed version.
//
// Rules: install only adds files and never edits an existing configuration
// file. A file is overwritten only if agent-mission-control wrote it and nobody has
// changed it since (tracked in a manifest with SHA-256 sums); a symlink is
// left alone (a development setup linking into a checkout). Commands that
// would change another tool's settings, such as enabling a shell extension,
// are printed, not run, unless Options.Enable is set.
//
// Packaged installs (an Arch or Fedora package that puts the binary in
// /usr/bin, the service in /usr/lib/systemd/user and the GNOME extension in
// /usr/share/gnome-shell/extensions) are detected: when the running binary is
// the packaged one, install uses the packaged service and extension instead
// of per-user copies (which would shadow them and go stale on the next
// package upgrade), and removes per-user copies it wrote earlier. The
// per-user integrations (OpenCode bridge, Claude Code hooks, Omarchy widget)
// are then symlinks into the package's copies under SystemShare, so a
// package upgrade updates them too.
package install

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Env is the world the installer acts on; tests substitute their own.
type Env struct {
	Home   string                                  // $HOME
	Exe    string                                  // the running binary
	Root   string                                  // prefix for system paths ("" = /); tests set it
	Assets fs.FS                                   // agentmissioncontrol.Assets
	Look   func(cmd string) bool                   // is cmd on PATH?
	Run    func(name string, args ...string) error // run a command (systemctl, ...)
	// Capture runs a command and returns its combined output, for version
	// detection. Nil disables it.
	Capture func(name string, args ...string) (string, error)
	Out     io.Writer
}

// Options select what to do.
type Options struct {
	Only   map[string]bool // component names; empty = everything detected
	DryRun bool            // print the plan, change nothing
	Force  bool            // overwrite files that are not ours or were modified
	Enable bool            // also run the "enable" commands (shell extension, bar placement)
}

// GNOMEUUID is the GNOME Shell extension's UUID (its directory name).
const GNOMEUUID = "agent-mission-control@rgolangh.github.io"

// Where distribution packages put the GNOME extension and the per-user
// integrations (packaging/ in the repository). The binary and the service
// are platform-specific: see service_linux.go.
const (
	SystemGNOME = "/usr/share/gnome-shell/extensions/" + GNOMEUUID
	// SystemShare holds the package's copies of the per-user integrations,
	// one directory per component (packaging/install-share.sh).
	SystemShare = "/usr/share/agent-mission-control"
)

// File is one file to write.
type File struct {
	Path string // absolute
	Data []byte
	Mode fs.FileMode
}

// Link is a symlink to put in place instead of files: a per-user
// integration pointing at the package's copy.
type Link struct {
	Path   string // the per-user path (file or directory)
	Target string // under SystemShare
}

// Component is one installable piece.
type Component struct {
	Name     string
	Detected bool   // the tool it integrates with is present
	Why      string // what was (not) found
	Files    []File
	Post     [][]string // commands run after writing files (best effort)
	Enable   [][]string // commands that change another tool's settings: printed unless Options.Enable
	Notes    []string   // shown after install
	// Supersede lists per-user files an earlier install wrote that a
	// packaged file now replaces: removed if ours and unchanged.
	Supersede []string
	// Link, when the package ships this integration, replaces Files: the
	// per-user path becomes a symlink to the packaged copy.
	Link *Link
	// Skip, if set, is why this component is left alone even if selected
	// (another tool manages it).
	Skip string
}

func (e Env) binDir() string  { return filepath.Join(e.Home, ".local", "bin") }
func (e Env) BinPath() string { return filepath.Join(e.binDir(), "amc") }
func (e Env) omarchyDir() string {
	return filepath.Join(e.Home, ".config", "omarchy", "plugins", "agent-mission-control")
}

// OmarchyGitManaged reports whether the Omarchy plugin directory is a git
// clone, i.e. was put there by `omarchy plugin add <repo>` (which names the
// directory after the manifest id, the same one install uses). Omarchy then
// owns it and updates it with `omarchy plugin update`.
func (e Env) OmarchyGitManaged() bool {
	return exists(filepath.Join(e.omarchyDir(), ".git"))
}

func (e Env) ManifestPath() string {
	return filepath.Join(e.Home, ".local", "share", "agent-mission-control", "install.json")
}

func (e Env) sys(p string) string { return filepath.Join(e.Root, p) }

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func samePath(a, b string) bool {
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	return err1 == nil && err2 == nil && ra == rb
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// tilde shortens a path under the home directory for display.
func tilde(e Env, p string) string {
	if rel, ok := strings.CutPrefix(p, e.Home+"/"); ok {
		return "~/" + rel
	}
	return p
}
