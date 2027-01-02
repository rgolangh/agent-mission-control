//go:build linux

// Package procs walks the process tree. On Linux it reads /proc.
package procs

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Ancestors returns pid and its ancestors, nearest first, stopping before
// init (pid 1). For an agent this is agent → shell → terminal emulator → …,
// which is what a UI needs to find the agent's terminal window.
func Ancestors(pid int) []int {
	var chain []int
	for i := 0; i < 32 && pid > 1; i++ {
		chain = append(chain, pid)
		pid = Parent(pid)
	}
	return chain
}

// Parent returns pid's parent, or 0 if unknown.
func Parent(pid int) int {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0
	}
	s := string(b)
	i := strings.LastIndexByte(s, ')') // comm may contain spaces and parens
	if i < 0 {
		return 0
	}
	f := strings.Fields(s[i+1:])
	if len(f) < 2 {
		return 0
	}
	ppid, _ := strconv.Atoi(f[1])
	return ppid
}

// Name returns the process's command name (/proc/<pid>/comm), or "".
func Name(pid int) string {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// Exe returns the absolute path the process was started from, or "": the
// target of /proc/<pid>/exe, which the kernel resolves through symlinks.
func Exe(pid int) string {
	if pid <= 0 {
		return ""
	}
	p, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil {
		return ""
	}
	return p
}

// Alive reports whether a process with this pid exists.
func Alive(pid int) bool {
	_, err := os.Stat(fmt.Sprintf("/proc/%d", pid))
	return err == nil
}

// StartTime identifies when the process started (clock ticks since boot), or
// 0 if unknown. With the pid it tells a process from a later one that was
// given the same number.
func StartTime(pid int) uint64 {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0
	}
	s := string(b)
	f := strings.Fields(s[strings.LastIndexByte(s, ')')+1:])
	if len(f) < 20 { // starttime is field 22; the first two are cut off
		return 0
	}
	t, _ := strconv.ParseUint(f[19], 10, 64)
	return t
}
