package main

import (
	"os"
	"strings"
	"testing"
)

// -discover works on macOS too (netstat/ps); the help text must not claim
// otherwise. The flag's own help string is registered inside serve(), so the
// source is the only place to check it without starting a daemon.
func TestHelpTextDoesNotClaimLinuxOnly(t *testing.T) {
	if strings.Contains(usageText, "Linux") {
		t.Errorf("usage text mentions Linux:\n%s", usageText)
	}
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(src), "\n") {
		if strings.Contains(line, "(Linux)") {
			t.Errorf("help text is Linux-only: %s", strings.TrimSpace(line))
		}
	}
}
