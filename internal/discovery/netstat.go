package discovery

import (
	"bufio"
	"io"
	"net/netip"
	"strconv"
	"strings"
)

// This file parses the output of the two macOS commands that together stand in
// for Linux's /proc:
//
//	netstat -anv -p tcp    every TCP socket, its state and its process:pid
//	ps -ww -p … -o pid=,uid=,args=   each process's owner and full argv
//
// The parsers are pure so they are unit-tested on every OS; the commands
// themselves run only on darwin (see enumerate_darwin.go).

// parseNetstatTCP extracts LISTEN rows from the text of
// `netstat -anv -p tcp`. The protocol column is tcp, tcp4, tcp6 or tcp46 (the
// last is a Go dual-stack listener); other protocols and states are skipped.
func parseNetstatTCP(r io.Reader) []listener {
	var out []listener
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 10 || !strings.HasPrefix(f[0], "tcp") || f[5] != "LISTEN" {
			continue
		}
		addr, port, ok := parseNetstatAddr(f[3], f[0])
		if !ok {
			continue
		}
		pid := netstatPID(f[6:])
		if pid <= 0 {
			continue // a kernel socket: no owning process
		}
		out = append(out, listener{Addr: addr, Port: port, PID: pid})
	}
	return out
}

// parseNetstatAddr decodes a netstat local address: "127.0.0.1.49504",
// "::1.49168", "fe80::1%lo0.8080" or the wildcards "*.55790" and "*.*".
// A wildcard becomes the unspecified address of the right family: tcp6 is
// IPv6-only, but tcp4 and tcp46 both reach IPv4 (probeHost then dials
// 127.0.0.1, which a dual-stack socket accepts).
func parseNetstatAddr(s, proto string) (netip.Addr, uint16, bool) {
	i := strings.LastIndexByte(s, '.')
	if i < 0 {
		return netip.Addr{}, 0, false
	}
	host, portStr := s[:i], s[i+1:]
	port, err := strconv.ParseUint(portStr, 10, 16)
	if err != nil {
		return netip.Addr{}, 0, false
	}
	if host == "*" {
		if proto == "tcp6" {
			return netip.IPv6Unspecified(), uint16(port), true
		}
		return netip.IPv4Unspecified(), uint16(port), true
	}
	if j := strings.LastIndexByte(host, '%'); j >= 0 {
		host = host[:j] // drop the zone: probeHost only needs the address
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, 0, false
	}
	return addr.Unmap(), uint16(port), true
}

// netstatPID returns the pid from netstat's process column, which prints
// name:pid. The name may contain spaces and parentheses ("Cursor Helper
// (P:2673") and the whole column is padded, so the pid is the last field whose
// text after the final colon is numeric; the numeric columns around it never
// contain a colon. Older macOS releases that print bare pid/epid columns
// therefore yield 0 (no process attached), as do kernel sockets.
func netstatPID(fields []string) int {
	for i := len(fields) - 1; i >= 0; i-- {
		j := strings.LastIndexByte(fields[i], ':')
		if j < 0 {
			continue
		}
		s := fields[i][j+1:]
		if s == "" || !isDigits(s) {
			continue
		}
		pid, err := strconv.Atoi(s)
		if err == nil && pid > 0 {
			return pid
		}
	}
	return 0
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// psLine is one row of `ps -o pid=,uid=,args=`.
type psLine struct {
	PID  int
	UID  int
	Args []string
}

// parsePSArgs maps each pid to its owner and argv. ps pads every column with
// spaces, so splitting on whitespace is enough; lines too short to be a row
// are skipped.
func parsePSArgs(r io.Reader) map[int]psLine {
	out := map[int]psLine{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 3 {
			continue
		}
		pid, err := strconv.Atoi(f[0])
		if err != nil || pid <= 0 {
			continue
		}
		uid, err := strconv.Atoi(f[1])
		if err != nil {
			continue
		}
		out[pid] = psLine{PID: pid, UID: uid, Args: f[2:]}
	}
	return out
}
