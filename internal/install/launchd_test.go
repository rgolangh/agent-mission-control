package install

import (
	"bytes"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// plistXML decodes a plist, failing on malformed XML, and returns the <key>
// names and the <string>/<integer> values in document order. Decoded values
// are what a plist reader would see, so they also prove the escaping.
func plistXML(t *testing.T, b []byte) (keys, values []string) {
	t.Helper()
	d := xml.NewDecoder(bytes.NewReader(b))
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("not well-formed XML: %v\n%s", err, b)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "key", "string", "integer":
			var s string
			if err := d.DecodeElement(&s, &se); err != nil {
				t.Fatalf("decode <%s>: %v\n%s", se.Name.Local, err, b)
			}
			if se.Name.Local == "key" {
				keys = append(keys, s)
			} else {
				values = append(values, s)
			}
		}
	}
	return keys, values
}

func hasStr(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func TestLaunchdPlistHasProgramEnvironmentAndLogs(t *testing.T) {
	const bin = "/Users/a & b/.local/bin/amc"
	const log = "/Users/a & b/Library/Logs/agent-mission-control.log"
	b := launchdPlist([]string{bin, "serve", "-discover"},
		map[string]string{"XDG_RUNTIME_DIR": "/run/user/<501>", "CODEX_HOME": "/Users/a & b/.codex"},
		log, log)

	keys, values := plistXML(t, b)
	for _, k := range []string{"Label", "ProgramArguments", "RunAtLoad", "KeepAlive", "SuccessfulExit",
		"ThrottleInterval", "EnvironmentVariables", "StandardOutPath", "StandardErrorPath"} {
		if !hasStr(keys, k) {
			t.Errorf("no %q key:\n%s", k, b)
		}
	}
	for _, k := range []string{"XDG_RUNTIME_DIR", "CODEX_HOME"} {
		if !hasStr(keys, k) {
			t.Errorf("no %q environment key:\n%s", k, b)
		}
	}
	for _, v := range []string{LaunchdLabel, bin, "serve", "-discover", "3", "/run/user/<501>", "/Users/a & b/.codex", log} {
		if !hasStr(values, v) {
			t.Errorf("no %q value (decoded):\n%s", v, b)
		}
	}
	for _, esc := range []string{"&amp;", "&lt;"} {
		if !bytes.Contains(b, []byte(esc)) {
			t.Errorf("not escaped (%q absent):\n%s", esc, b)
		}
	}
	if bytes.Contains(b, []byte("a & b")) {
		t.Errorf("raw '&' left in the XML:\n%s", b)
	}
}

func TestLaunchdPlistOmitsEmptySections(t *testing.T) {
	for name, b := range map[string][]byte{
		"nil env, no logs": launchdPlist([]string{"/bin/x", "serve"}, nil, "", ""),
		"no env, no logs":  launchdPlist([]string{"/bin/x", "serve"}, map[string]string{}, "", ""),
	} {
		keys, _ := plistXML(t, b)
		for _, k := range []string{"EnvironmentVariables", "StandardOutPath", "StandardErrorPath"} {
			if hasStr(keys, k) {
				t.Errorf("%s: %q must be omitted:\n%s", name, k, b)
			}
		}
	}
}

// The plist a tarball ships is static, so it cannot know the user's paths:
// it runs the binary through $HOME and leaves logging to the installer's own
// plist.
func TestPortableLaunchdPlist(t *testing.T) {
	p := filepath.Join("..", "..", "packaging", "launchd", LaunchdLabel+".plist")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	keys, values := plistXML(t, b)
	for _, k := range []string{"Label", "ProgramArguments", "RunAtLoad"} {
		if !hasStr(keys, k) {
			t.Errorf("no %q key:\n%s", k, b)
		}
	}
	for _, v := range []string{LaunchdLabel, "/bin/sh", "-c", `exec "$HOME/.local/bin/amc" serve -discover`} {
		if !hasStr(values, v) {
			t.Errorf("no %q value:\n%s", v, b)
		}
	}
	for _, k := range []string{"StandardOutPath", "StandardErrorPath", "EnvironmentVariables"} {
		if hasStr(keys, k) {
			t.Errorf("%q cannot be portable:\n%s", k, b)
		}
	}
}
