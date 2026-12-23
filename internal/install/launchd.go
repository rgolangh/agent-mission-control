// launchd describes the macOS LaunchAgent. Untagged so the plist format is
// tested on every platform, and shared with `amc doctor` and the tarball's
// static plist.

package install

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"sort"
)

// LaunchdLabel names the LaunchAgent: the plist's file name and the job's
// target under gui/<uid>.
const LaunchdLabel = "io.github.rgolangh.agent-mission-control"

// launchdThrottleSeconds is the minimum time between launches after a crash,
// matching systemd's RestartSec=3.
const launchdThrottleSeconds = 3

// launchdPlist returns a LaunchAgent that runs prog at login and keeps it
// running: RunAtLoad starts it, KeepAlive{SuccessfulExit:false} restarts it
// after a crash but not after a clean exit (systemd's Restart=on-failure).
// env, stdout and stderr may be empty, in which case the section is left out.
// A LaunchAgent inherits no shell environment, so anything the daemon needs
// from it must be in env, with absolute paths: a plist does not expand "~".
func launchdPlist(prog []string, env map[string]string, stdout, stderr string) []byte {
	var b bytes.Buffer
	echo := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }

	b.WriteString(xml.Header)
	echo(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">`)
	echo(`<plist version="1.0">`)
	echo(`<dict>`)
	echo("\t<key>Label</key>")
	echo("\t<string>%s</string>", escXML(LaunchdLabel))
	echo("\t<key>ProgramArguments</key>")
	echo("\t<array>")
	for _, p := range prog {
		echo("\t\t<string>%s</string>", escXML(p))
	}
	echo("\t</array>")
	if len(env) > 0 {
		echo("\t<key>EnvironmentVariables</key>")
		echo("\t<dict>")
		keys := make([]string, 0, len(env))
		for k := range env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			echo("\t\t<key>%s</key>", escXML(k))
			echo("\t\t<string>%s</string>", escXML(env[k]))
		}
		echo("\t</dict>")
	}
	echo("\t<key>RunAtLoad</key>")
	echo("\t<true/>")
	echo("\t<key>KeepAlive</key>")
	echo("\t<dict>")
	echo("\t\t<key>SuccessfulExit</key>")
	echo("\t\t<false/>")
	echo("\t</dict>")
	echo("\t<key>ThrottleInterval</key>")
	echo("\t<integer>%d</integer>", launchdThrottleSeconds)
	if stdout != "" {
		echo("\t<key>StandardOutPath</key>")
		echo("\t<string>%s</string>", escXML(stdout))
	}
	if stderr != "" {
		echo("\t<key>StandardErrorPath</key>")
		echo("\t<string>%s</string>", escXML(stderr))
	}
	echo(`</dict>`)
	echo(`</plist>`)
	return b.Bytes()
}

// escXML escapes a value for plist text. Paths really do contain "&" and
// quotes now and then, and a home directory may contain almost anything.
func escXML(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s)) // cannot fail on a bytes.Buffer
	return b.String()
}
