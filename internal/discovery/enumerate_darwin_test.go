//go:build darwin

package discovery

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestEnumerateDarwin(t *testing.T) {
	me := os.Getuid()
	netstatOut := netstatHeader + strings.Join([]string{
		listenLine("tcp4", "127.0.0.1.5001", "opencode:100"),
		listenLine("tcp6", "*.5001", "opencode:100"), // same pid+port, wildcard loses
		listenLine("tcp6", "*.5005", "opencode:500"), // wildcard first...
		listenLine("tcp4", "192.168.1.5.5005", "opencode:500"),
		listenLine("tcp4", "127.0.0.1.5002", "node:200"),
		listenLine("tcp4", "127.0.0.1.5003", "opencode:300"), // another user
		listenLine("tcp4", "127.0.0.1.5004", "python3:400"),  // not OpenCode
	}, "\n")
	psOut := fmt.Sprintf(" %d %d /usr/local/bin/opencode\n", 100, me) +
		fmt.Sprintf(" %d %d /usr/local/bin/node /opt/opencode/bin/opencode\n", 200, me) +
		fmt.Sprintf(" %d %d /usr/local/bin/opencode\n", 300, me+1) +
		fmt.Sprintf(" %d %d python3 -m http.server\n", 400, me) +
		fmt.Sprintf(" %d %d /usr/local/bin/opencode\n", 500, me)

	var psArgs []string
	run := func(name string, args ...string) ([]byte, error) {
		switch filepath.Base(name) {
		case "netstat":
			return []byte(netstatOut), nil
		case "ps":
			psArgs = args
			return []byte(psOut), nil
		}
		return nil, fmt.Errorf("unexpected command %q", name)
	}

	got := enumerateDarwin(run, IsOpenCode)
	want := []candidate{
		{pid: 100, url: "http://127.0.0.1:5001"},
		{pid: 500, url: "http://192.168.1.5:5005"},
		{pid: 200, url: "http://127.0.0.1:5002"},
	}
	if len(got) != len(want) {
		t.Fatalf("candidates = %+v, want %+v", got, want)
	}
	seen := map[candidate]bool{}
	for _, c := range got {
		seen[c] = true
	}
	for _, c := range want {
		if !seen[c] {
			t.Errorf("missing candidate %+v in %+v", c, got)
		}
	}

	// One ps call, with -ww (no argv truncation) and every listening pid.
	joined := strings.Join(psArgs, " ")
	if !strings.Contains(joined, "-ww") {
		t.Errorf("ps args = %q, want -ww", joined)
	}
	for _, pid := range []string{"100", "200", "300", "400", "500"} {
		if !strings.Contains(joined, pid) {
			t.Errorf("ps args = %q, missing pid %s", joined, pid)
		}
	}
}

func TestEnumerateDarwinCommandFailure(t *testing.T) {
	failNetstat := func(name string, args ...string) ([]byte, error) {
		if filepath.Base(name) == "netstat" {
			return nil, errors.New("netstat failed")
		}
		return []byte(""), nil
	}
	if got := enumerateDarwin(failNetstat, IsOpenCode); got != nil {
		t.Errorf("netstat failure: candidates = %+v", got)
	}

	failPS := func(name string, args ...string) ([]byte, error) {
		if filepath.Base(name) == "netstat" {
			return []byte(netstatHeader + listenLine("tcp4", "127.0.0.1.5001", "opencode:100")), nil
		}
		return nil, errors.New("ps failed")
	}
	if got := enumerateDarwin(failPS, IsOpenCode); got != nil {
		t.Errorf("ps failure: candidates = %+v", got)
	}
}

// TestMain doubles as the fake OpenCode server for TestLiveDiscover: with
// AMC_FAKE_OPENCODE=1 the test binary serves /global/health, prints its port
// and waits to be killed.
func TestMain(m *testing.M) {
	if os.Getenv("AMC_FAKE_OPENCODE") == "1" {
		serveFakeOpenCode()
		return
	}
	os.Exit(m.Run())
}

func serveFakeOpenCode() {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(ln.Addr().(*net.TCPAddr).Port)
	srv := &http.Server{Handler: healthy("9.9.9")}
	_ = srv.Serve(ln)
}

// startFakeServer runs this test binary as a fake OpenCode server whose argv[0]
// is argv0, and returns its pid and port.
func startFakeServer(t *testing.T, argv0 string) (*exec.Cmd, int) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Args = []string{argv0}
	cmd.Env = append(os.Environ(), "AMC_FAKE_OPENCODE=1")
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
	})
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("child %s did not print its port: %v", argv0, err)
	}
	port, err := strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatalf("child %s port %q: %v", argv0, line, err)
	}
	return cmd, port
}

// TestLiveDiscover proves the real netstat/ps path works on this machine:
// this test binary runs twice as a fake OpenCode server, once under the name
// opencode (must be discovered, with its real pid) and once as python3 (must
// not be).
func TestLiveDiscover(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	opencodeCmd, port := startFakeServer(t, "opencode")
	_, pythonPort := startFakeServer(t, "python3")
	wantURL := fmt.Sprintf("http://127.0.0.1:%d", port)

	var got []Endpoint
	for i := 0; i < 30; i++ {
		got = New().Scan(ctx)
		if endpointAt(got, wantURL) != nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	ep := endpointAt(got, wantURL)
	if ep == nil {
		t.Fatalf("live discovery did not find %s; endpoints = %+v", wantURL, got)
	}
	if ep.PID != opencodeCmd.Process.Pid {
		t.Errorf("endpoint pid = %d, want %d", ep.PID, opencodeCmd.Process.Pid)
	}
	if ep.Version != "9.9.9" || ep.API != 1 {
		t.Errorf("endpoint = %+v, want version 9.9.9 API 1", ep)
	}
	if pyURL := fmt.Sprintf("http://127.0.0.1:%d", pythonPort); endpointAt(got, pyURL) != nil {
		t.Errorf("python3 server %s was discovered", pyURL)
	}
}

func endpointAt(eps []Endpoint, url string) *Endpoint {
	for i := range eps {
		if eps[i].URL == url {
			return &eps[i]
		}
	}
	return nil
}
