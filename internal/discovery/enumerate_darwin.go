//go:build darwin

package discovery

import (
	"bytes"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// platformEnumerate maps listening sockets to processes on macOS. There is no
// /proc: netstat names the owning process, and ps says who that process is.
// The binaries are addressed by absolute path so PATH cannot redirect them.
func platformEnumerate(procRoot string, match func(ProcInfo) bool) []candidate {
	return enumerateDarwin(execOutput, match)
}

// execOutput runs a command and returns its stdout.
func execOutput(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).Output()
}

// enumerateDarwin is platformEnumerate with the process sources injected.
// Only this user's processes are kept: ps happily prints everyone's argv, so
// the uid filter is what stops another user's server from being attached.
func enumerateDarwin(run func(name string, args ...string) ([]byte, error), match func(ProcInfo) bool) []candidate {
	out, err := run("/usr/sbin/netstat", "-anv", "-p", "tcp")
	if err != nil {
		return nil
	}
	listeners := parseNetstatTCP(bytes.NewReader(out))
	if len(listeners) == 0 {
		return nil
	}

	// One ps call for every pid that owns a listening socket.
	seenPID := map[int]bool{}
	var pids []string
	for _, l := range listeners {
		if !seenPID[l.PID] {
			seenPID[l.PID] = true
			pids = append(pids, strconv.Itoa(l.PID))
		}
	}
	// -ww keeps ps from truncating long argv.
	out, err = run("/bin/ps", "-ww", "-p", strings.Join(pids, ","), "-o", "pid=,uid=,args=")
	if err != nil {
		return nil
	}
	procs := parsePSArgs(bytes.NewReader(out))

	// One candidate per (pid, port): a server listening on both families shows
	// up twice. A concrete address beats a wildcard, whichever comes first.
	type socket struct {
		pid  int
		port uint16
	}
	best := map[socket]listener{}
	var order []socket
	for _, l := range listeners {
		p, ok := procs[l.PID]
		if !ok || p.UID != os.Getuid() || len(p.Args) == 0 {
			continue
		}
		if !match(ProcInfo{PID: l.PID, Comm: filepath.Base(p.Args[0]), Args: p.Args}) {
			continue
		}
		k := socket{l.PID, l.Port}
		prev, ok := best[k]
		if !ok {
			order = append(order, k)
		} else if !prev.Addr.IsUnspecified() {
			continue
		}
		best[k] = l
	}

	cands := make([]candidate, 0, len(order))
	for _, k := range order {
		l := best[k]
		cands = append(cands, candidate{k.pid, "http://" + net.JoinHostPort(probeHost(l.Addr), strconv.Itoa(int(k.port)))})
	}
	return cands
}
