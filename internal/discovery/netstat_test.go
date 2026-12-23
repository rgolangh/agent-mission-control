package discovery

import (
	"fmt"
	"net/netip"
	"os"
	"reflect"
	"strings"
	"testing"
)

const netstatHeader = "Active Internet connections (including servers)\n" +
	"Proto Recv-Q Send-Q  Local Address          Foreign Address        (state)      rxbytes     txbytes  rhiwat  shiwat   process:pid   state  options    genc\n"

// netstatLine renders one row in the shape `netstat -anv -p tcp` prints on
// macOS, with proc in the process:pid column.
func netstatLine(proto, local, foreign, state, proc string) string {
	return fmt.Sprintf("%-5s %6s %6s  %-22s %-22s %-10s %12s %12s %7s %7s %18s %8s %8s %10s %8s %s",
		proto, "0", "0", local, foreign, state, "0", "0", "131072", "131072", proc,
		"00100", "00000002", "00000000000035cd", "00000001", "00000800")
}

func listenLine(proto, local, proc string) string {
	return netstatLine(proto, local, "*.*", "LISTEN", proc)
}

func TestParseNetstatTCP(t *testing.T) {
	in := netstatHeader + strings.Join([]string{
		// A Go dual-stack listener: tcp46, wildcard. Must not be dropped.
		listenLine("tcp46", "*.54026", "amc:1234"),
		// One server on both families.
		listenLine("tcp4", "*.55790", "rapportd:1185"),
		listenLine("tcp6", "*.55790", "rapportd:1185"),
		// The process name contains spaces and a parenthesis.
		listenLine("tcp4", "127.0.0.1.49504", "Cursor Helper (P:2673"),
		listenLine("tcp6", "::1.49168", "opencode:4242"),
		// Kernel socket: the process column is a bare number, no pid.
		listenLine("tcp4", "*.63493", "00100"),
		// Not a LISTEN row.
		netstatLine("tcp4", "192.168.1.111.50886", "142.251.110.18.443", "ESTABLISHED", "Google Chrome He:58084"),
		// Not TCP.
		listenLine("udp4", "*.5353", "mDNSResponder:123"),
		// Malformed.
		"tcp4 0 0",
	}, "\n")

	got := parseNetstatTCP(strings.NewReader(in))
	want := []listener{
		{Addr: netip.IPv4Unspecified(), Port: 54026, PID: 1234},
		{Addr: netip.IPv4Unspecified(), Port: 55790, PID: 1185},
		{Addr: netip.IPv6Unspecified(), Port: 55790, PID: 1185},
		{Addr: netip.MustParseAddr("127.0.0.1"), Port: 49504, PID: 2673},
		{Addr: netip.MustParseAddr("::1"), Port: 49168, PID: 4242},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseNetstatTCP =\n%+v\nwant\n%+v", got, want)
	}
}

func TestParseNetstatAddr(t *testing.T) {
	tests := []struct {
		addr, proto string
		wantAddr    netip.Addr
		wantPort    uint16
		wantOK      bool
	}{
		{"*.54026", "tcp46", netip.IPv4Unspecified(), 54026, true},
		{"*.55790", "tcp4", netip.IPv4Unspecified(), 55790, true},
		{"*.55790", "tcp6", netip.IPv6Unspecified(), 55790, true},
		{"127.0.0.1.49504", "tcp4", netip.MustParseAddr("127.0.0.1"), 49504, true},
		{"::1.49168", "tcp6", netip.MustParseAddr("::1"), 49168, true},
		{"::ffff:127.0.0.1.4096", "tcp6", netip.MustParseAddr("127.0.0.1"), 4096, true},
		{"fe80::1%lo0.8080", "tcp6", netip.MustParseAddr("fe80::1"), 8080, true},
		{"*.*", "tcp4", netip.Addr{}, 0, false},             // no port
		{"127.0.0.1.70000", "tcp4", netip.Addr{}, 0, false}, // port too large
		{"127.0.0.1.x", "tcp4", netip.Addr{}, 0, false},
		{"", "tcp4", netip.Addr{}, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.addr, func(t *testing.T) {
			addr, port, ok := parseNetstatAddr(tt.addr, tt.proto)
			if ok != tt.wantOK || addr != tt.wantAddr || port != tt.wantPort {
				t.Errorf("parseNetstatAddr(%q, %q) = %v, %d, %v; want %v, %d, %v",
					tt.addr, tt.proto, addr, port, ok, tt.wantAddr, tt.wantPort, tt.wantOK)
			}
		})
	}
}

func TestParsePSArgs(t *testing.T) {
	in := fmt.Sprintf(" %5d %6d /usr/libexec/rapportd\n", 1185, 501) +
		fmt.Sprintf(" %5d %6d Cursor Helper (Plugin): extension-host\n", 2673, 501) +
		fmt.Sprintf(" %5d %6d /usr/local/bin/node /opt/opencode/bin/opencode --port 4096\n", 4242, 0) +
		"  not a row\n"

	got := parsePSArgs(strings.NewReader(in))
	want := map[int]psLine{
		1185: {PID: 1185, UID: 501, Args: []string{"/usr/libexec/rapportd"}},
		2673: {PID: 2673, UID: 501, Args: []string{"Cursor", "Helper", "(Plugin):", "extension-host"}},
		4242: {PID: 4242, UID: 0, Args: []string{"/usr/local/bin/node", "/opt/opencode/bin/opencode", "--port", "4096"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parsePSArgs =\n%+v\nwant\n%+v", got, want)
	}
}

func TestParsePSArgsKeepsCurrentUID(t *testing.T) {
	me := os.Getuid()
	got := parsePSArgs(strings.NewReader(fmt.Sprintf(" 42 %d /usr/local/bin/opencode\n", me)))
	if p, ok := got[42]; !ok || p.UID != me {
		t.Fatalf("parsePSArgs = %+v, want uid %d", got, me)
	}
}
