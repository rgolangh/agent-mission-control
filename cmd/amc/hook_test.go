package main

import "testing"

func TestFindClaude(t *testing.T) {
	lookup := func(names map[int]string) func(int) string {
		return func(pid int) string { return names[pid] }
	}
	tests := []struct {
		name  string
		names map[int]string
		exes  map[int]string
		pids  []int
		want  int
	}{
		{"linux comm", map[int]string{10: "bash", 11: "claude", 12: "node"}, nil, []int{10, 11, 12}, 11},
		{"npm install on macOS", map[int]string{10: "bash", 11: "claude.exe"}, nil, []int{10, 11}, 11},
		// macOS names the process after the resolved target, which for the
		// native installer is a version number; the execve path it reports is
		// the symlink, so the basename "claude" is what matches.
		{"native installer on macOS", map[int]string{10: "bash", 11: "2.1.42"},
			map[int]string{11: "/Users/a/.local/bin/claude"}, []int{10, 11}, 11},
		// Linux resolves /proc/<pid>/exe through the symlink, so the version
		// directory is the only Claude Code marker left.
		{"native installer on Linux", map[int]string{10: "bash", 11: "2.1.42"},
			map[int]string{11: "/home/a/.local/share/claude/versions/2.1.42"}, []int{10, 11}, 11},
		// A launcher whose name says nothing: the executable path does.
		{"exe named claude", map[int]string{10: "bash", 11: "node"},
			map[int]string{11: "/Users/a/.local/bin/claude"}, []int{10, 11}, 11},
		{"nearest first", map[int]string{10: "claude", 11: "claude"}, nil, []int{11, 10}, 11},
		{"no match", map[int]string{10: "bash", 11: "vim"}, nil, []int{10, 11}, 0},
		{"lookalike name", map[int]string{10: "claude-code"}, nil, []int{10}, 0},
		{"lookalike exe", map[int]string{10: "node"},
			map[int]string{10: "/opt/claudette/bin/run"}, []int{10}, 0},
		{"no ancestors", nil, nil, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := findClaude(tt.pids, lookup(tt.names), lookup(tt.exes)); got != tt.want {
				t.Errorf("findClaude(%v) = %d, want %d", tt.pids, got, tt.want)
			}
		})
	}
}

// Values as Claude Code 2.1.358 gives them to its hooks.
func TestUnattended(t *testing.T) {
	for _, tt := range []struct {
		name, attended, entrypoint string
		want                       bool
	}{
		{"claude -p", "0", "sdk-cli", true},
		{"terminal", "1", "cli", false},
		{"claude -p started inside the desktop app", "0", "claude-desktop", true},
		{"older claude -p", "", "sdk-cli", true},
		{"older terminal", "", "cli", false},
		{"unknown", "", "", false},
	} {
		env := map[string]string{"CLAUDE_CODE_SESSION_ATTENDED": tt.attended, "CLAUDE_CODE_ENTRYPOINT": tt.entrypoint}
		if got := unattended(func(k string) string { return env[k] }); got != tt.want {
			t.Errorf("%s: unattended = %v, want %v", tt.name, got, tt.want)
		}
	}
}
