//go:build darwin

// launchd LaunchAgent: what amc install writes and runs on macOS.

package install

import (
	"os"
	"path/filepath"
	"strconv"
)

// servicePath is the LaunchAgent plist install writes.
func (e Env) servicePath() string {
	return filepath.Join(e.Home, "Library", "LaunchAgents", LaunchdLabel+".plist")
}

// serviceTool is the command that controls the job.
func serviceTool() string { return "launchctl" }

// serviceContents is the LaunchAgent, running the installed binary with
// absolute paths (a plist does not expand "~") and logging to ~/Library/Logs.
func (e Env) serviceContents() []byte {
	log := filepath.Join(e.Home, "Library", "Logs", "agent-mission-control.log")
	return launchdPlist([]string{e.BinPath(), "serve", "-discover"}, serviceEnv(), log, log)
}

// serviceEnv is the environment a LaunchAgent does not inherit: the
// variables that move the daemon's socket and another agent's history. Only
// what is set at install time is baked in; an empty variable means unset, so
// the platform fallbacks apply to both daemon and CLI alike.
func serviceEnv() map[string]string {
	env := map[string]string{}
	for _, k := range []string{"XDG_RUNTIME_DIR", "CODEX_HOME"} {
		if v := os.Getenv(k); v != "" {
			env[k] = v
		}
	}
	return env
}

// servicePost loads the job. One shell script, because launchd offers no
// "reload": it boots the old job out (ignoring "not loaded"), makes sure the
// log directory exists, enables the job and bootstraps it, retrying for about
// three seconds because a job that was just booted out is not immediately
// available again. The last attempt runs without 2>/dev/null so launchd's
// reason reaches the user. The plist path is a positional parameter, so spaces
// and quotes in the home directory need no quoting. RunAtLoad starts the
// daemon; a failure here is a warning, not an install failure.
func (e Env) servicePost() [][]string {
	domain, target := launchdDomain(), launchdTarget()
	script := `launchctl bootout "` + target + `" 2>/dev/null || true
mkdir -p "$HOME/Library/Logs"
launchctl enable "` + target + `" 2>/dev/null || true
i=0
while :; do
	if launchctl bootstrap "` + domain + `" "$1" 2>/dev/null; then
		break
	fi
	i=$((i+1))
	if [ "$i" -ge 10 ]; then
		# Last try with launchd's own message: it names the reason.
		launchctl bootstrap "` + domain + `" "$1" || exit 1
		break
	fi
	sleep 0.3
done`
	return [][]string{{"/bin/sh", "-c", script, "sh", e.servicePath()}}
}

// serviceStopCmd boots the job out. Idempotent: uninstalling a job that was
// never loaded must not fail.
func serviceStopCmd() []string {
	return []string{"/bin/sh", "-c", `launchctl bootout "` + launchdTarget() + `" 2>/dev/null || true`}
}

// serviceReloadCmd: launchd has no separate reload; bootstrap already reads
// the plist anew.
func serviceReloadCmd() []string { return nil }

// extraStopDirs are macOS's home-directory directories, which uninstall
// never removes. Applications is the user's own: the app bundle inside it
// goes, the directory stays.
func extraStopDirs() []string { return []string{"Library", "Library/LaunchAgents", "Applications"} }

// packagedWhy is unused: there is no macOS package.
func (e Env) packagedWhy() string { return "" }

// Packaged is always false: the macOS tarball is a bare binary the user puts
// in place with amc install.
func (e Env) Packaged() bool { return false }

func launchdDomain() string { return "gui/" + strconv.Itoa(os.Getuid()) }

func launchdTarget() string { return launchdDomain() + "/" + LaunchdLabel }
