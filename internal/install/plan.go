// plan.go builds the list of components install would put in place.

package install

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Plan lists every component, detected or not.
func Plan(e Env) ([]Component, error) {
	var comps []Component

	packaged := e.Packaged()
	core := Component{Name: "daemon", Detected: true, Why: "always"}
	if packaged {
		// The package owns the binary and the service; a per-user file of
		// the same name would override the packaged one.
		core.Why = e.packagedWhy()
		core.Supersede = []string{e.BinPath(), e.servicePath()}
	} else {
		if e.Exe != "" && !samePath(e.Exe, e.BinPath()) {
			data, err := os.ReadFile(e.Exe)
			if err != nil {
				return nil, err
			}
			core.Files = append(core.Files, File{e.BinPath(), data, 0o755})
		}
		if p := e.servicePath(); p != "" {
			core.Files = append(core.Files, File{p, e.serviceContents(), 0o644})
		}
	}
	core.Post = e.servicePost()
	if !packaged && e.servicePath() == "" {
		core.Notes = []string{"no service manager on this platform: run `amc serve -discover` yourself."}
	}
	comps = append(comps, core)

	oc := Component{Name: "opencode"}
	oc.Detected, oc.Why = detect(e, "opencode", filepath.Join(e.Home, ".config", "opencode"))
	if opencodeV2(e) {
		// The v2 shared service is discovered and driven over its own HTTP
		// API; the bridge plugin exists only for v1 and fails to load on v2
		// (which logs a warning in every session), so none is installed and
		// an earlier one is superseded.
		oc.Why += "; v2: the daemon attaches to the shared service, no plugin"
		oc.Supersede = []string{bridgePath(e)}
		oc.Notes = []string{"OpenCode v2 detected: the daemon attaches to its shared service directly; no plugin needed."}
		comps = append(comps, oc)
	} else {
		if f, err := assetFiles(e.Assets, "integrations/opencode", filepath.Join(e.Home, ".config", "opencode", "plugins"), "agent-mission-control-bridge.js"); err == nil {
			oc.Files = f
		} else {
			return nil, err
		}
		linkPackaged(e, &oc, bridgePath(e), "opencode/agent-mission-control-bridge.js")
		oc.Notes = []string{"New `opencode` sessions are discovered automatically; restart open ones."}
		comps = append(comps, oc)
	}

	cc := Component{Name: "claude-code"}
	cc.Detected, cc.Why = detect(e, "claude", filepath.Join(e.Home, ".claude"))
	if f, err := assetFiles(e.Assets, "integrations/claude-code", filepath.Join(e.Home, ".claude", "skills", "agent-mission-control")); err == nil {
		cc.Files = f
	} else {
		return nil, err
	}
	linkPackaged(e, &cc, filepath.Join(e.Home, ".claude", "skills", "agent-mission-control"), "claude-code")
	cc.Notes = []string{"Loads in new Claude Code sessions as agent-mission-control@skills-dir (run /reload-plugins in open ones)."}
	comps = append(comps, cc)

	pi := Component{Name: "omp"}
	pi.Detected, pi.Why = detect(e, "omp", "")
	if pi.Detected {
		// `omp plugin link` symlinks the staging dir into the active
		// profile's plugin directory, so every new omp session loads the
		// extension. omp owns the link; amc owns the staged files.
		ompStage := filepath.Join(e.Home, ".local", "share", "agent-mission-control", "omp")
		f, err := assetFiles(e.Assets, "integrations/omp", ompStage)
		if err != nil {
			return nil, err
		}
		pi.Files = f
		pi.Post = [][]string{{"omp", "plugin", "link", ompStage}}
		pi.Notes = []string{"Loads in new omp sessions (per profile: rerun for other --profile setups)."}
	}
	comps = append(comps, pi)

	om := Component{Name: "omarchy"}
	om.Detected, om.Why = detect(e, "omarchy-shell", "")
	if f, err := assetFiles(e.Assets, "ui/omarchy", e.omarchyDir()); err == nil {
		om.Files = f
	} else {
		return nil, err
	}
	linkPackaged(e, &om, e.omarchyDir(), "omarchy")
	om.Post = [][]string{{"omarchy-shell", "-q", "shell", "rescanPlugins"}}
	om.Enable = [][]string{{"omarchy", "plugin", "enable", "agent-mission-control"}}
	if e.OmarchyGitManaged() {
		om.Skip = "installed with `omarchy plugin add` (git clone in " + tilde(e, e.omarchyDir()) + "); update it with `omarchy plugin update`"
	}
	comps = append(comps, om)

	gn := Component{Name: "gnome"}
	gn.Detected, gn.Why = detect(e, "gnome-shell", "")
	f, err := assetFiles(e.Assets, "ui/gnome", filepath.Join(e.Home, ".local", "share", "gnome-shell", "extensions", GNOMEUUID))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if packaged && exists(e.sys(SystemGNOME)) {
		// A user extension of the same UUID would shadow the packaged one.
		gn.Why += "; extension packaged in " + SystemGNOME
		for _, x := range f {
			gn.Supersede = append(gn.Supersede, x.Path)
		}
	} else {
		gn.Files = f
	}
	gn.Enable = [][]string{{"gnome-extensions", "enable", GNOMEUUID}}
	gn.Notes = []string{"On Wayland, GNOME Shell loads new extensions after you log out and back in."}
	comps = append(comps, gn)

	mb, found, err := menubarComponent(e)
	if err != nil {
		return nil, err
	}
	if found {
		comps = append(comps, mb)
	}

	return comps, nil
}

// linkPackaged makes c a symlink to the package's copy of it, if the
// running binary is the packaged one and the package ships it: the files it
// would have written become Supersede (an earlier per-user copy is removed
// so the link can take its place).
func linkPackaged(e Env, c *Component, path, share string) {
	target := e.sys(filepath.Join(SystemShare, share))
	if !e.Packaged() || !exists(target) {
		return
	}
	for _, f := range c.Files {
		c.Supersede = append(c.Supersede, f.Path)
	}
	c.Files = nil
	c.Link = &Link{Path: path, Target: target}
	c.Why += "; linked to " + filepath.Join(SystemShare, share)
}

func detect(e Env, cmd, dir string) (bool, string) {
	if e.Look != nil && e.Look(cmd) {
		return true, cmd + " found on PATH"
	}
	if dir != "" {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return true, dir + " exists"
		}
	}
	return false, cmd + " not found"
}

// opencodeV2 reports whether the opencode on PATH speaks the v2 API (the
// shared background service). `opencode --version` prints e.g.
// "opencode v2.2.5"; unknown output counts as v1, so a failed probe never
// skips the v1 bridge.
func opencodeV2(e Env) bool {
	if e.Capture == nil {
		return false
	}
	out, err := e.Capture("opencode", "--version")
	if err != nil {
		return false
	}
	for _, f := range strings.Fields(strings.TrimSpace(strings.ToLower(out))) {
		if v, ok := strings.CutPrefix(f, "v"); ok {
			if major, _, ok := strings.Cut(v, "."); ok && major == "2" {
				return true
			}
		}
	}
	return false
}

// bridgePath is where the v1 bridge plugin is installed.
func bridgePath(e Env) string {
	return filepath.Join(e.Home, ".config", "opencode", "plugins", "agent-mission-control-bridge.js")
}

// assetFiles maps every embedded file under srcDir to dstDir. If names are
// given, only those files are taken.
func assetFiles(assets fs.FS, srcDir, dstDir string, names ...string) ([]File, error) {
	var out []File
	err := fs.WalkDir(assets, srcDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel := strings.TrimPrefix(p, srcDir+"/")
		if len(names) > 0 && !contains(names, rel) {
			return nil
		}
		data, err := fs.ReadFile(assets, p)
		if err != nil {
			return err
		}
		out = append(out, File{filepath.Join(dstDir, filepath.FromSlash(rel)), data, 0o644})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, err
}
