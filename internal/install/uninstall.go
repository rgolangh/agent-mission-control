// uninstall.go removes what install wrote and controls the service.

package install

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Uninstall removes what install wrote and is unchanged, and stops the
// service. Modified files are kept unless Force.
func Uninstall(e Env, opt Options) error {
	m := e.LoadManifest()
	if len(m.Files) == 0 && len(m.Links) == 0 && !m.PackagedService {
		fmt.Fprintln(e.Out, "nothing installed by amc install")
		return nil
	}
	// What the files about to go are still being used by (the macOS app's
	// login item), said before anything is removed.
	if note := menubarUninstallNote(e, m); note != "" {
		fmt.Fprintf(e.Out, "  note: %s\n", note)
	}
	// Only touch the service if install put it there (or enabled the
	// packaged one): an uninstall of, say, just the GNOME extension must not
	// stop a daemon set up some other way.
	_, ownsService := m.Files[e.servicePath()]
	ownsService = ownsService || m.PackagedService
	controlsService := e.Look != nil && e.Look(serviceTool())
	if cmd := serviceStopCmd(); ownsService && len(cmd) > 0 && !opt.DryRun && controlsService {
		_ = e.Run(cmd[0], cmd[1:]...)
	}
	// The agents own their registration of the staged extension (omp's
	// plugin link, pi's settings entry); only they can remove it, and only
	// if the staged dir is going away.
	for name, remove := range map[string][]string{
		"omp": {"omp", "plugin", "uninstall", "agent-mission-control"},
		"pi":  {"pi", "remove", extensionStage(e, "pi")},
	} {
		_, staged := m.Files[filepath.Join(extensionStage(e, name), "amc.mjs")]
		if staged && !opt.DryRun && e.Look != nil && e.Look(name) {
			_ = e.Run(remove[0], remove[1:]...)
		}
	}
	paths := make([]string, 0, len(m.Files))
	for p := range m.Files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	dirs := map[string]bool{}
	for _, p := range paths {
		// Install never writes through a symlink, and uninstall must not
		// delete through one: the path may now lead into a checkout.
		if underSymlink(e.Home, p) {
			fmt.Fprintf(e.Out, "  kept       %s (symlink: left alone)\n", tilde(e, p))
			delete(m.Files, p)
			continue
		}
		// Replaced by `omarchy plugin add` since: its clone's files may
		// match what install wrote, but they are omarchy's now.
		if e.OmarchyGitManaged() && strings.HasPrefix(p, e.omarchyDir()+string(filepath.Separator)) {
			fmt.Fprintf(e.Out, "  kept       %s (managed by omarchy plugin)\n", tilde(e, p))
			delete(m.Files, p)
			continue
		}
		cur, err := os.ReadFile(p)
		switch {
		case err != nil:
			fmt.Fprintf(e.Out, "  gone       %s\n", tilde(e, p))
		case sum(cur) != m.Files[p] && !opt.Force:
			fmt.Fprintf(e.Out, "  kept       %s (modified since install)\n", tilde(e, p))
			continue
		default:
			fmt.Fprintf(e.Out, "  remove     %s\n", tilde(e, p))
			if !opt.DryRun {
				if err := os.Remove(p); err != nil {
					return err
				}
			}
		}
		delete(m.Files, p)
		dirs[filepath.Dir(p)] = true
	}
	links := make([]string, 0, len(m.Links))
	for p := range m.Links {
		links = append(links, p)
	}
	sort.Strings(links)
	for _, p := range links {
		if t, err := os.Readlink(p); err != nil || t != m.Links[p] {
			fmt.Fprintf(e.Out, "  gone       %s (no longer our link)\n", tilde(e, p))
		} else {
			fmt.Fprintf(e.Out, "  unlink     %s\n", tilde(e, p))
			if !opt.DryRun {
				if err := os.Remove(p); err != nil {
					return err
				}
			}
		}
		delete(m.Links, p)
		dirs[filepath.Dir(p)] = true
	}
	if opt.DryRun {
		fmt.Fprintln(e.Out, "dry run: nothing changed")
		return nil
	}
	removeEmptyDirs(e, dirs)
	if len(m.Files) == 0 && len(m.Links) == 0 {
		_ = os.Remove(e.ManifestPath())
		_ = os.Remove(filepath.Dir(e.ManifestPath()))
	} else if err := e.saveManifest(m); err != nil {
		return err
	}
	if cmd := serviceReloadCmd(); ownsService && len(cmd) > 0 && controlsService {
		_ = e.Run(cmd[0], cmd[1:]...)
	}
	return nil
}
