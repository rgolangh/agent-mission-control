// serve.go is `amc serve`: the daemon. It parses flags, starts one runner
// per kind of agent (opencode.go, codex.go, push.go) feeding a shared
// store, and serves the store's API (listenAndServe).

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rgolangh/agent-mission-control/internal/adapter"
	"github.com/rgolangh/agent-mission-control/internal/daemon"
	"github.com/rgolangh/agent-mission-control/internal/paths"
)

const (
	defaultListen        = "127.0.0.1:4200"
	completedIdleDefault = 10 * time.Hour
	saveEvery            = 5 * time.Second
)

// server is what every agent runner shares: the store and the log.
type server struct {
	ctx     context.Context
	store   *daemon.Store
	logf    func(string, ...any)
	logText bool // also log agent-written text (see changeLine)
}

// every calls f every d until the daemon stops.
func (s *server) every(d time.Duration, f func(now time.Time)) {
	tick := time.NewTicker(d)
	defer tick.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case now := <-tick.C:
			f(now)
		}
	}
}

// judge runs the done/stuck rules on a turn end, updating ev, and returns
// the rule as a log suffix ("" if the turn could not be read).
func (s *server) judge(r adapter.TurnReader, ev *adapter.SourceEvent, id string) string {
	v, err := daemon.JudgeTurn(s.ctx, r, ev)
	if err != nil {
		s.logf("%s reading last turn: %v", id, err)
		return ""
	}
	return "  (rule: " + v.Rule + ")"
}

func serve(args []string) error {
	daemon.Version = version
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	listen := fs.String("listen", defaultListen, "TCP address for token-authenticated clients such as the desktop widget (empty disables)")
	password := fs.String("opencode-password", os.Getenv("OPENCODE_SERVER_PASSWORD"), "basic auth password for non-discovered OpenCode servers")
	var servers stringList
	fs.Var(&servers, "opencode", "OpenCode server base URL (repeatable; default http://localhost:4096)")
	discover := fs.Bool("discover", false, "automatically discover local listening OpenCode servers and the default Codex app-server socket")
	discoverEvery := fs.Duration("discover-interval", 3*time.Second, "how often -discover rescans")
	hungAfter := fs.Duration("hung-after", 15*time.Minute, "flag a running workflow as stuck after this long with no activity at all (0 disables)")
	openCodeIdleAfter := fs.Duration("opencode-idle-after", time.Hour, "remove a completed OpenCode workflow after this long with no activity (0 keeps them)")
	logText := fs.Bool("log-text", false, "also log agent-written text (messages, titles); off by default because the journal persists it")
	codexSocket := fs.String("codex-socket", "", "watch a shared Codex app-server Unix socket (or 'default')")
	cacheLifetime := fs.Duration("cache-lifetime", 30*time.Minute, "assumed cache lifetime for warning estimates")
	cacheLead := fs.Duration("cache-warning-lead", 5*time.Minute, "warn this long before the assumed cache lifetime (0 disables)")
	completedIdleAfter := fs.Duration("completed-idle-after", completedIdleDefault, "remove done/failed workflows after this long without activity (0 disables)")
	stateFile := fs.String("state-file", paths.State(), "keep workflow state here across restarts (empty disables; a second daemon needs its own)")
	_ = fs.Parse(args)
	if *discover && *discoverEvery <= 0 {
		return fmt.Errorf("discover interval must be positive")
	}
	if *completedIdleAfter < 0 {
		return fmt.Errorf("completed workflow retention must be non-negative")
	}
	warningAfter, err := cacheWarningAfter(*cacheLifetime, *cacheLead)
	if err != nil {
		return err
	}
	defaultCodexSocket, err := codexDefaultSocket()
	if err != nil && (*codexSocket == "default" || *discover) {
		return err
	}
	if *codexSocket == "default" {
		*codexSocket = defaultCodexSocket
	}
	if len(servers) == 0 && !*discover {
		servers = stringList{"http://localhost:4096"}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	store := daemon.NewStore()
	store.SetCachePolicy(*cacheLifetime, warningAfter)
	s := &server{
		ctx:     ctx,
		store:   store,
		logText: *logText,
		logf: func(format string, a ...any) {
			fmt.Fprintf(os.Stderr, "%s [mc] %s\n", time.Now().Format("15:04:05"), fmt.Sprintf(format, a...))
		},
	}

	// Before any adapter starts, so their events land on the restored entries.
	if *stateFile != "" {
		n, err := store.Restore(*stateFile, time.Now())
		if err != nil {
			s.logf("not restoring state: %v", err)
		} else if n > 0 {
			s.logf("restored %d workflow(s) from %s", n, *stateFile)
		}
	}

	s.runCodex(*codexSocket, defaultCodexSocket, *discover, *discoverEvery)
	s.runOpenCode(openCodeConfig{
		servers:       servers,
		password:      *password,
		discover:      *discover,
		discoverEvery: *discoverEvery,
		idleAfter:     *openCodeIdleAfter,
	})

	mux := http.NewServeMux()
	mux.Handle("/", daemon.Handler(store))
	agents := s.pushAgents()
	for _, a := range agents {
		mux.Handle("POST /hooks/"+a.name, daemon.Guard(a.hooks))
	}
	go s.every(10*time.Second, func(now time.Time) { s.sweep(agents, *completedIdleAfter, now) })

	if *hungAfter > 0 {
		go s.every(30*time.Second, func(now time.Time) {
			for _, id := range store.FlagHung(now, *hungAfter) {
				s.logf("%s stuck — no activity for over %s", id, *hungAfter)
			}
		})
	}
	if warningAfter > 0 {
		go s.every(3*time.Second, func(now time.Time) {
			for _, w := range store.CacheWarnings(now) {
				if w.Overdue {
					s.logf("%s cache may already be cold (estimate; actual expiry unknown)", w.WorkflowID)
				} else {
					s.logf("%s cache may expire soon; send a follow-up if needed (estimate; actual expiry unknown)", w.WorkflowID)
				}
			}
		})
	}

	// Saving starts only once the socket is ours: a second daemon that is
	// about to refuse to start must not touch the first one's state.
	save := func() {
		if err := store.Save(*stateFile); err != nil {
			s.logf("saving state: %v", err)
		}
	}
	serving := false
	err = listenAndServe(ctx, mux, *listen, s.logf, func() {
		if *stateFile == "" {
			return
		}
		serving = true
		go s.every(saveEvery, func(time.Time) { save() })
	})
	if serving {
		save()
	}
	return err
}

func cacheWarningAfter(lifetime, lead time.Duration) (time.Duration, error) {
	if lifetime <= 0 || lead < 0 || lead >= lifetime {
		return 0, fmt.Errorf("cache warning lead must be non-negative and shorter than its positive assumed lifetime")
	}
	if lead == 0 {
		return 0, nil
	}
	return lifetime - lead, nil
}

// listenAndServe serves the API on two listeners:
//   - a Unix socket in the per-user runtime dir (mode 0700 dir, 0600 socket)
//     for the CLI, hooks and MCP: the filesystem is the authentication, and
//     no other user can squat it;
//   - optionally TCP loopback for clients that can't use a socket (the QML
//     widget), requiring a bearer token that is regenerated on every start
//     and written to a 0600 file only this user can read.
func listenAndServe(ctx context.Context, mux http.Handler, listen string, logf func(string, ...any), onServing func()) error {
	if err := paths.EnsureRuntimeDir(); err != nil {
		return err
	}
	sock := paths.Socket()
	if c, err := net.Dial("unix", sock); err == nil {
		c.Close()
		return fmt.Errorf("another amc daemon is already serving %s", sock)
	}
	_ = os.Remove(sock) // stale socket from a previous run
	ul, err := net.Listen("unix", sock)
	if err != nil {
		return err
	}
	if err := os.Chmod(sock, 0o600); err != nil {
		ul.Close()
		return err
	}
	servers := []*http.Server{newServer(mux)}
	listeners := []net.Listener{ul}
	logf("API on unix:%s (try: amc list)", sock)

	if listen != "" {
		tl, err := net.Listen("tcp", listen)
		if err != nil {
			ul.Close()
			return err
		}
		token, err := writeToken()
		if err != nil {
			ul.Close()
			tl.Close()
			return err
		}
		// While the daemon is down its port is free for anyone to bind, so
		// clients must not find a token to present to whoever does.
		defer removeToken(token)
		servers = append(servers, newServer(daemon.RequireToken(token, mux)))
		listeners = append(listeners, tl)
		logf("API on http://%s (token in %s)", tl.Addr(), paths.Token())
	}

	onServing()
	errc := make(chan error, len(servers))
	for i := range servers {
		go func(srv *http.Server, l net.Listener) { errc <- srv.Serve(l) }(servers[i], listeners[i])
	}
	select {
	case <-ctx.Done():
	case err := <-errc:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for _, srv := range servers {
		_ = srv.Shutdown(shutdown)
	}
	_ = os.Remove(sock)
	return nil
}

// newServer bounds how long a client may take to send its request headers
// and how long an idle keep-alive connection is kept, so local processes
// can't pile up connections before authenticating. There is no read or write
// timeout: answers wait on the agent, and responses are small.
func newServer(h http.Handler) *http.Server {
	return &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}
}

// removeToken deletes the token file if it still holds token (it is not
// another daemon's).
func removeToken(token string) {
	if cur, err := paths.ReadSecret(paths.Token()); err == nil && cur == token {
		_ = os.Remove(paths.Token())
	}
}

// writeToken creates a fresh random token and stores it, mode 0600, at
// paths.Token(). Written only after the TCP port is bound, so a client never
// reads a token meant for a different process on that port.
func writeToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b)
	tmp := paths.Token() + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := f.WriteString(token + "\n"); err != nil {
		f.Close()
		return "", err
	}
	if err := f.Chmod(0o600); err != nil { // in case tmp pre-existed with other permissions
		f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return token, os.Rename(tmp, paths.Token())
}

// changeLine describes a state change for the log: the source, its new
// status and the deciding rule. Agent-written text (the message and the
// workflow's title) is included only with -log-text: the journal is
// persistent, and that text can quote secrets an agent printed. The store
// holds it cleaned of control characters.
func changeLine(store *daemon.Store, id string, ev adapter.SourceEvent, rule string, withText bool) string {
	what := string(ev.Status)
	switch {
	case ev.Gone:
		what = "gone"
	case ev.Ended && ev.Status == "":
		what = "ended, verdict stands"
	case ev.Ended:
		what += " (ended)"
	}
	line := id + " " + what + rule
	if !withText {
		return line
	}
	msg := adapter.CleanText(ev.Message)
	if wf, ok := store.Get(store.WorkflowFor(ev)); ok && !ev.Gone {
		msg = wf.Message
		if wf.Title != "" {
			msg += "  [" + wf.Title + "]"
		}
	}
	return line + " — " + msg
}
