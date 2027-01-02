//go:build !linux && !darwin

// Package procs walks the process tree. This platform is not supported yet,
// so every function returns zero values.
package procs

// Ancestors returns nil: this platform has no process tree support.
func Ancestors(pid int) []int { return nil }

// Parent returns 0: this platform has no process tree support.
func Parent(pid int) int { return 0 }

// Name returns "": this platform has no process tree support.
func Name(pid int) string { return "" }

// Exe returns "": this platform has no process tree support.
func Exe(pid int) string { return "" }

// Alive returns false: this platform has no process tree support.
func Alive(pid int) bool { return false }

// StartTime returns 0: this platform has no process tree support.
func StartTime(pid int) uint64 { return 0 }
