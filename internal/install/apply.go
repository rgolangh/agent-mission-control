// apply.go carries the plan out and, on uninstall, removes what it wrote.

package install

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Install applies the plan for the selected components.
func Install(e Env, version string, opt Options) error {
	comps, err := Plan(e)
	if err != nil {
		return err
	}
	m := e.LoadManifest()
	var blocked []string
	var chosen []Component
	for _, c := range comps {
		if !selected(c, opt) {
			why := c.Why
			if len(opt.Only) > 0 {
				why = "not selected"
			}
			fmt.Fprintf(e.Out, "- %-12s skipped (%s)\n", c.Name, why)
			continue
		}
		if c.Skip != "" {
			fmt.Fprintf(e.Out, "- %-12s skipped (%s)\n", c.Name, c.Skip)
			continue
		}
		if len(c.Files) == 0 && len(c.Supersede) == 0 && c.Link == nil {
			fmt.Fprintf(e.Out, "- %-12s nothing to install in this build\n", c.Name)
			continue
		}
		chosen = append(chosen, c)
		fmt.Fprintf(e.Out, "+ %-12s (%s)\n", c.Name, c.Why)
		ls := LinkMissing
		if c.Link != nil {
			ls = LinkStatus(e, m, c)
		}
		for _, p := range c.Supersede {
			switch superseded(e, m, p) {
			case Ours, UpToDate:
				fmt.Fprintf(e.Out, "    %-22s %s\n", "remove (packaged)", tilde(e, p))
			case Missing, Symlink:
			default:
				if ls != LinkBlocked { // reported once, below
					fmt.Fprintf(e.Out, "    %-22s %s\n", "WARNING: shadows package", tilde(e, p))
				}
			}
		}
		if c.Link != nil {
			fmt.Fprintf(e.Out, "    %-22s %s -> %s\n", ls, tilde(e, c.Link.Path), c.Link.Target)
			if ls == LinkBlocked && !opt.Force {
				blocked = append(blocked, c.Link.Path)
			}
		}
		for _, f := range c.Files {
			s := State(e.Home, m, f.Path, f.Data)
			fmt.Fprintf(e.Out, "    %-22s %s\n", s, tilde(e, f.Path))
			if (s == Foreign || s == Modified) && !opt.Force {
				blocked = append(blocked, f.Path)
			}
		}
		if opt.DryRun {
			for _, cmd := range c.Post {
				fmt.Fprintf(e.Out, "    %-22s %s\n", "run", oneLine(cmd))
			}
		}
	}
	if len(blocked) > 0 {
		return fmt.Errorf("refusing to overwrite %d file(s) not written by agent-mission-control or changed since (use --force): %s",
			len(blocked), strings.Join(blocked, ", "))
	}
	if opt.DryRun {
		fmt.Fprintln(e.Out, "dry run: nothing changed")
		return nil
	}

	dirs := map[string]bool{}
	for _, c := range chosen {
		for _, p := range c.Supersede {
			if s := superseded(e, m, p); s == Ours || s == UpToDate {
				if err := os.Remove(p); err != nil {
					return err
				}
				delete(m.Files, p)
				dirs[filepath.Dir(p)] = true
			}
		}
		if c.Link != nil {
			if err := applyLink(e, m, c, dirs); err != nil {
				return err
			}
		}
		for _, f := range c.Files {
			switch State(e.Home, m, f.Path, f.Data) {
			case Symlink:
				continue
			case UpToDate:
				m.Files[f.Path] = sum(f.Data)
				continue
			}
			if err := writeAtomic(f.Path, f.Data, f.Mode); err != nil {
				return err
			}
			m.Files[f.Path] = sum(f.Data)
		}
	}
	removeEmptyDirs(e, dirs)
	for _, c := range chosen {
		if c.Name == "daemon" && len(c.Files) == 0 {
			m.PackagedService = true
		}
	}
	m.Version = version
	if err := e.saveManifest(m); err != nil {
		return err
	}

	for _, c := range chosen {
		for _, cmd := range c.Post {
			if e.Look != nil && !e.Look(cmd[0]) {
				continue
			}
			if err := e.Run(cmd[0], cmd[1:]...); err != nil {
				fmt.Fprintf(e.Out, "  warning: %s: %v\n", strings.Join(cmd, " "), err)
			}
		}
		for _, cmd := range c.Enable {
			if opt.Enable {
				if err := e.Run(cmd[0], cmd[1:]...); err != nil {
					fmt.Fprintf(e.Out, "  warning: %s: %v\n", strings.Join(cmd, " "), err)
				}
			} else {
				fmt.Fprintf(e.Out, "  to enable %s: %s\n", c.Name, strings.Join(cmd, " "))
			}
		}
		for _, n := range c.Notes {
			fmt.Fprintf(e.Out, "  note: %s\n", n)
		}
	}
	return nil
}

// applyLink replaces whatever is left at c.Link.Path (the superseded copies
// are already removed; with --force, anything else too) with the symlink.
func applyLink(e Env, m Manifest, c Component, dirs map[string]bool) error {
	l := c.Link
	switch LinkStatus(e, m, c) {
	case LinkUpToDate:
		m.Links[l.Path] = l.Target
		return nil
	case LinkOther:
		return nil
	}
	removeEmptyDirs(e, dirs)
	if st, err := os.Lstat(l.Path); err == nil {
		if st.IsDir() {
			// Only empty directories remain unless --force (LinkStatus).
			if err := os.RemoveAll(l.Path); err != nil {
				return err
			}
		} else if err := os.Remove(l.Path); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(l.Path), 0o755); err != nil {
		return err
	}
	if err := os.Symlink(l.Target, l.Path); err != nil {
		return err
	}
	m.Links[l.Path] = l.Target
	return nil
}

// removeEmptyDirs removes directories install created that are now empty,
// walking up but never past well-known roots (it stops at the first
// non-empty directory, so ~/.config and friends always survive).
func removeEmptyDirs(e Env, dirs map[string]bool) {
	stop := map[string]bool{e.Home: true}
	wellKnown := []string{".config", ".local", ".local/bin", ".local/share", ".claude", ".claude/skills",
		".config/opencode", ".config/opencode/plugins", ".config/omarchy", ".config/omarchy/plugins",
		".local/share/gnome-shell", ".local/share/gnome-shell/extensions"}
	wellKnown = append(wellKnown, extraStopDirs()...) // the service manager's directories
	for _, d := range wellKnown {
		stop[filepath.Join(e.Home, d)] = true
	}
	list := make([]string, 0, len(dirs))
	for d := range dirs {
		list = append(list, d)
	}
	sort.Slice(list, func(i, j int) bool { return len(list[i]) > len(list[j]) }) // deepest first
	for _, d := range list {
		for ; !stop[d] && strings.HasPrefix(d, e.Home+string(filepath.Separator)); d = filepath.Dir(d) {
			if isSymlink(d) || os.Remove(d) != nil { // fails unless empty; a link may be one install just made
				break
			}
		}
	}
}

// oneLine renders a command for the dry-run plan. macOS's launchctl sequence
// is a multi-line shell script; its first line is enough to show what runs.
func oneLine(cmd []string) string {
	s := strings.Join(cmd, " ")
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i] + " …"
	}
	return s
}

func selected(c Component, opt Options) bool {
	if len(opt.Only) > 0 {
		return opt.Only[c.Name]
	}
	return c.Detected
}
