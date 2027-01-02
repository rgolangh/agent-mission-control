//go:build darwin

// Package procs walks the process tree. On macOS it asks the kernel through
// sysctl and checks liveness with kill(pid, 0), so it needs no cgo and the
// releases still cross-compile.
package procs

import (
	"bytes"
	"errors"

	"golang.org/x/sys/unix"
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
	return parentOf(kinfoProc(pid))
}

// Name returns the process's command name (P_comm), or "".
func Name(pid int) string {
	return nameOf(kinfoProc(pid))
}

// Exe returns the path that was given to execve for the process, or "". That
// is the string the caller passed, so it can be relative and symlinks are not
// resolved: a launcher invoked as ./bin/claude comes back as "./bin/claude",
// while a PATH lookup comes back as the absolute path the shell resolved.
//
// Unlike Linux's /proc/<pid>/exe, this does not reveal the real executable, so
// complement it with Name: the kernel names a process after the *resolved*
// executable's base name, so the Claude Code native installer (a version
// number such as 2.1.42) is recognisable through Name while its path is
// ~/.local/bin/claude.
func Exe(pid int) string {
	if pid <= 0 {
		return ""
	}
	// kern.procargs2 is int32 argc, then the NUL-terminated exec path, then
	// padding before argv.
	b, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil || len(b) <= 4 {
		return ""
	}
	b = bytes.TrimLeft(b[4:], "\x00")
	if i := bytes.IndexByte(b, 0); i > 0 {
		return string(b[:i])
	}
	return ""
}

// Alive reports whether a process with this pid exists. Signal 0 is the
// existence check: EPERM means the process is there but owned by someone else.
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := unix.Kill(pid, 0)
	return err == nil || errors.Is(err, unix.EPERM)
}

// kinfoProc returns the process's kernel info, or nil.
func kinfoProc(pid int) *unix.KinfoProc {
	if pid <= 0 {
		return nil
	}
	k, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return nil
	}
	return k
}

func parentOf(k *unix.KinfoProc) int {
	if k == nil {
		return 0
	}
	return int(k.Eproc.Ppid)
}

func nameOf(k *unix.KinfoProc) string {
	if k == nil {
		return ""
	}
	comm := k.Proc.P_comm[:]
	if i := bytes.IndexByte(comm, 0); i >= 0 {
		comm = comm[:i]
	}
	return string(comm)
}

// StartTime identifies when the process started (microseconds since the
// epoch), or 0 if unknown. With the pid it tells a process from a later one
// that was given the same number.
func StartTime(pid int) uint64 {
	k := kinfoProc(pid)
	if k == nil {
		return 0
	}
	t := k.Proc.P_starttime
	return uint64(t.Sec)*1_000_000 + uint64(t.Usec)
}
