// Command amc is the workflow state daemon and its CLI.
//
//	amc serve  [-listen 127.0.0.1:4200] [-opencode URL]... [-discover]
//	amc list   [-addr URL] [-json]
//	amc mcp    [-addr URL]
//
// `serve` subscribes to each OpenCode server given with -opencode (start
// OpenCode with `opencode --port N`, or `opencode serve --port N`), folds the
// normalized events into per-workflow state, and serves that state over HTTP.
// The OpenCode servers do not need to be running yet; serve keeps retrying.
// `list` asks a running daemon for the current state of every workflow.
// `mcp` serves the same state, plus answer/send, as MCP tools on stdio, so an
// orchestrating agent can drive the workflows (see mcp.go).
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	neturl "net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/rgolangh/agent-mission-control/internal/adapter"
	"github.com/rgolangh/agent-mission-control/internal/claudecode"
	"github.com/rgolangh/agent-mission-control/internal/codex"
	"github.com/rgolangh/agent-mission-control/internal/daemon"
	"github.com/rgolangh/agent-mission-control/internal/discovery"
	"github.com/rgolangh/agent-mission-control/internal/omp"
	"github.com/rgolangh/agent-mission-control/internal/opencode"
	"github.com/rgolangh/agent-mission-control/internal/paths"
	"github.com/rgolangh/agent-mission-control/internal/procs"
)

const (
	defaultListen        = "127.0.0.1:4200"
	staleness            = 45 * time.Second
	claudeIdleAfter      = 24 * time.Hour
	completedIdleDefault = 10 * time.Hour
  ompIdleAfter         = 24 * time.Hour
)

// commands maps every CLI name, aliases included, to its handler.
var commands = map[string]func([]string) error{
	"serve":     serve,
	"list":      status,
	"status":    status, // alias of list
	"get":       show,
	"show":      show, // alias of get
	"answer":    answer,
	"send":      send,
	"mcp":       mcpServe,
	"install":   installCmd,
	"uninstall": uninstallCmd,
	"doctor":    doctor,
	"judge":     judgeCmd,
	"version":   versionCmd,
	"--version": versionCmd,
	"hook":      func(args []string) error { _ = hook(args); os.Exit(0); return nil }, // a hook must never fail the agent
	"help":      help,
	"-h":        help,
	"--help":    help,
}

func help([]string) error { usage(); return nil }

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	cmd, ok := commands[os.Args[1]]
	if !ok {
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
		usage()
	}
	if err := cmd(os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "amc:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, usageText)
	os.Exit(2)
}

const usageText = `usage:
  amc serve  [-listen 127.0.0.1:4200] [-opencode URL]... [-codex-socket PATH] [-discover] [-completed-idle-after 10h] [-log-text]
  amc list   [-addr URL] [-json]                 list workflows (alias: status)
  amc get    [-addr URL] [-json] <id>            pending asks + history (alias: show)
  amc answer [-addr URL] [-ask ID] <id> <choice> answer a pending ask
  amc send   [-addr URL] <id> <text...>          send free text when no ask is pending
  amc mcp    [-addr URL]                         MCP server on stdio (for agents)
  amc install   [-dry-run] [-only a,b] [-enable] [-force]
                                    binary, user service, agent plugins, desktop UI
  amc uninstall [-dry-run] [-force]             remove what install wrote
  amc doctor                                    check the whole setup
  amc judge [-all] [-only RULES] <transcript.jsonl|file|->
                                    run the done/stuck rules (replay a transcript)
  amc version
<id> is the ID column from list (a unique suffix is enough). <choice> is an
option's number or label; for a permission: once | always | reject.
`

// stringList is a repeatable string flag.
type stringList []string

func (l *stringList) String() string     { return strings.Join(*l, ",") }
func (l *stringList) Set(v string) error { *l = append(*l, v); return nil }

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
	logf := func(format string, a ...any) {
		fmt.Fprintf(os.Stderr, "%s [mc] %s\n", time.Now().Format("15:04:05"), fmt.Sprintf(format, a...))
	}
	if *codexSocket != "" {
		client := codex.New(*codexSocket, store, logf)
		go client.Run(ctx)
		logf("watching Codex at %s", *codexSocket)
	} else if *discover {
		go func() {
			tick := time.NewTicker(*discoverEvery)
			defer tick.Stop()
			for {
				if info, err := os.Stat(defaultCodexSocket); err == nil && info.Mode()&os.ModeSocket != 0 {
					logf("discovered Codex app-server at %s", defaultCodexSocket)
					codex.New(defaultCodexSocket, store, logf).Run(ctx)
					return
				}
				select {
				case <-ctx.Done():
					return
				case <-tick.C:
				}
			}
		}()
	}
	if warningAfter > 0 {
		go func() {
			tick := time.NewTicker(3 * time.Second)
			defer tick.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case now := <-tick.C:
					for _, w := range store.CacheWarnings(now) {
						if w.Overdue {
							logf("%s cache may already be cold (estimate; actual expiry unknown)", w.WorkflowID)
						} else {
							logf("%s cache may expire soon; send a follow-up if needed (estimate; actual expiry unknown)", w.WorkflowID)
						}
					}
				}
			}
		}()
	}

	// watchClient runs one OpenCode adapter until ctx is cancelled, with an
	// already-built client (the v2 service is attached with its own
	// password, not the bridge token). pid is the server's process when
	// discovery found it (0 for -opencode URLs).
	watchClient := func(ctx context.Context, client *opencode.Client, url string, pid int) {
		onEvent := func(env opencode.Envelope) {
			if sid := opencode.SessionOf(env); sid != "" {
				live := store.WorkflowFor(adapter.SourceEvent{Adapter: "opencode", SourceID: sid})
				if store.Touch(live, time.Now()) {
					logf("%s resumed after being flagged as hung", live)
				}
			}
			ev, ok := opencode.Normalize(env)
			if !ok {
				return
			}
			ev.PID = pid
			id := store.WorkflowFor(ev) // a subagent's events belong to its parent's workflow
			rule := ""
			// A subagent's turn ending is not the workflow's: its idle is dropped anyway.
			if ev.TurnEnded && id == daemon.WorkflowID(ev) {
				if v, err := daemon.JudgeTurn(ctx, client, &ev); err != nil {
					logf("%s:%s reading last turn: %v", ev.Adapter, ev.SourceID, err)
				} else {
					rule = "  (rule: " + v.Rule + ")"
				}
			}
			changed := store.Apply(ev)
			store.Bind(id, client, url) // answer/send route back through this server
			if changed {
				logf("%s", changeLine(store, daemon.WorkflowID(ev), ev, rule, *logText))
			} else if ev.SourceID == "" {
				logf("ignored unattributed event (%s)", ev.Status)
			}
		}
		client.SubscribeWithHooks(ctx, staleness, opencode.Hooks{
			OnEvent:      onEvent,
			OnLog:        func(msg string) { logf("%s: %s", url, msg) },
			OnSyncStart:  func() { store.BeginSync(url) },
			OnSynced:     func() { store.EndSync(url, time.Now()) },
			OnDisconnect: func() { store.MarkStale(url, "lost connection to OpenCode at "+url) },
		})
		// Only reached when ctx is cancelled: discovery saw the server go away.
		store.MarkStale(url, "OpenCode at "+url+" went away")
	}

	// watch attaches with the default credentials: the -opencode-password
	// flag for explicit URLs, the bridge token for discovered v1 servers.
	watch := func(ctx context.Context, url string, pid int) {
		watchClient(ctx, newOpenCodeClient(url, pid, *password), url, pid)
	}

	// attachClients keeps the v2 service's workflows pointed at the TUIs they
	// are open in: the service itself runs under the service manager, so
	// its ancestry has no terminal for a UI to focus (issue #31).
	attachClients := func(ctx context.Context, ep discovery.Endpoint) {
		u, err := neturl.Parse(ep.URL)
		if err != nil {
			return
		}
		port, err := strconv.ParseUint(u.Port(), 10, 16)
		if err != nil {
			return
		}
		scanner := discovery.New()
		tick := time.NewTicker(*discoverEvery)
		defer tick.Stop()
		for {
			clients := scanner.Clients(ep.PID, uint16(port))
			store.AttachClients(ep.URL, func(sid, dir string) int {
				return discovery.ClientFor(clients, sid, dir)
			})
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
		}
	}

	explicit := map[string]bool{}
	for _, url := range servers {
		explicit[discovery.Canonical(url)] = true
		go watch(ctx, url, 0)
		logf("watching OpenCode at %s", url)
	}

	if *discover {
		go func() {
			active := map[string]context.CancelFunc{} // by discovery.Endpoint.Key()
			for ch := range discovery.New().Watch(ctx, *discoverEvery) {
				ep := ch.Endpoint
				switch ch.Kind {
				case discovery.Added:
					if explicit[discovery.Canonical(ep.URL)] {
						continue // already covered by -opencode
					}
					if ep.API == 2 {
						// The v2 shared service: attach with its own password,
						// but only after it proves it is the process behind the
						// port (a same-user impostor must not get the password).
						pw, err := opencode.ServicePassword()
						if err != nil {
							logf("found OpenCode v2 at %s (pid %d) but cannot read its service password: %v", ep.URL, ep.PID, err)
							continue
						}
						if !opencode.VerifyService(ctx, ep.URL, pw, ep.PID) {
							logf("found OpenCode v2 at %s (pid %d) but it did not verify as that process; not watching", ep.URL, ep.PID)
							continue
						}
						wctx, cancel := context.WithCancel(ctx)
						active[ep.Key()] = cancel
						logf("discovered OpenCode v2 service at %s (pid %d)", ep.URL, ep.PID)
						client := opencode.New(ep.URL)
						client.Password, client.API = pw, 2
						go watchClient(wctx, client, ep.URL, ep.PID)
						go attachClients(wctx, ep)
						continue
					}
					if ep.AuthRequired {
						logf("found password-protected OpenCode at %s (pid %d); not sending credentials during discovery, configure it explicitly with -opencode", ep.URL, ep.PID)
						continue
					}
					wctx, cancel := context.WithCancel(ctx)
					active[ep.Key()] = cancel
					logf("discovered OpenCode %s at %s (pid %d)", ep.Version, ep.URL, ep.PID)
					go watch(wctx, ep.URL, ep.PID)
				case discovery.Removed:
					if cancel, ok := active[ep.Key()]; ok {
						cancel()
						delete(active, ep.Key())
						logf("OpenCode at %s (pid %d) went away; stopped watching", ep.URL, ep.PID)
						if !procs.Alive(ep.PID) {
							// The process exited (tab closed): its sessions are over,
							// not just unreachable. Wait for watch to mark them stale
							// first, so the drop wins.
							go func(url string) {
								time.Sleep(time.Second)
								if n := store.DropOrigin(url); n > 0 {
									logf("dropped %d workflow(s) of exited OpenCode at %s", n, url)
								}
							}(ep.URL)
						}
					}
				}
			}
		}()
		logf("discovering OpenCode servers every %s", *discoverEvery)
	}

	if *hungAfter > 0 {
		go func() {
			tick := time.NewTicker(30 * time.Second)
			defer tick.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case now := <-tick.C:
					for _, id := range store.FlagHung(now, *hungAfter) {
						logf("%s stuck — no activity for over %s", id, *hungAfter)
					}
				}
			}
		}()
	}

	// OpenCode has no per-session "client attached" signal, so finished
	// sessions would otherwise pile up while their server keeps running.
	if *openCodeIdleAfter > 0 {
		go func() {
			tick := time.NewTicker(time.Minute)
			defer tick.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case now := <-tick.C:
					for _, id := range store.PruneIdle("opencode", now, *openCodeIdleAfter) {
						logf("%s expired completed workflow after %s idle", id, *openCodeIdleAfter)
					}
				}
			}
		}()
	}

	// Claude Code: push-based, through `amc hook claude-code`. This maintenance
	// loop also expires completed workflows for every adapter.
	cc := claudecode.New()
	mux := http.NewServeMux()
	mux.Handle("/", daemon.Handler(store))
	mux.Handle("POST /hooks/claude-code", daemon.Guard(claudeHooks(ctx, store, cc, logf, *logText)))
	// omp: push-based, through the amc extension posting to /hooks/omp.
	oc := omp.New()
	mux.Handle("POST /hooks/omp", daemon.Guard(ompHooks(ctx, store, oc, logf, *logText)))
	go func() {
		tick := time.NewTicker(10 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				now := time.Now()
				for _, id := range store.PruneIdle("", now, *completedIdleAfter) {
					if strings.HasPrefix(id, claudecode.Name+":") {
						cc.Forget(strings.TrimPrefix(id, claudecode.Name+":"))
					}
					logf("%s expired completed workflow after %s idle", id, *completedIdleAfter)
				}
				for id, alive := range cc.Alive() {
					if alive {
						continue
					}
					cc.Forget(id)
					ev := adapter.SourceEvent{Adapter: claudecode.Name, SourceID: id, Gone: true, Status: adapter.StatusDone, Timestamp: time.Now()}
					if store.Apply(ev) {
						logf("%s:%s gone — claude process exited", claudecode.Name, id)
					}
				}
				for _, id := range cc.ExpireIdle(now, claudeIdleAfter) {
					logf("%s:%s expired adapter state after %s idle", claudecode.Name, id, claudeIdleAfter)
				}
			}
		}
	}()

	// omp sessions die with their process; a killed omp sends no
	// session_end, so the sweep is how the daemon notices.
	go func() {
		tick := time.NewTicker(10 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-tick.C:
				for id, alive := range oc.Alive() {
					if alive {
						continue
					}
					oc.Forget(id)
					ev := adapter.SourceEvent{Adapter: omp.Name, SourceID: id, Gone: true, Status: adapter.StatusDone, Timestamp: time.Now()}
					if store.Apply(ev) {
						logf("%s:%s gone — omp process exited", omp.Name, id)
					}
				}
				for _, id := range oc.ExpireIdle(now, ompIdleAfter) {
					logf("%s:%s expired adapter state after %s idle", omp.Name, id, ompIdleAfter)
				}
				for _, id := range store.PruneIdle(omp.Name, now, ompIdleAfter) {
					oc.Forget(strings.TrimPrefix(id, omp.Name+":"))
					logf("%s expired completed workflow after %s idle", id, ompIdleAfter)
				}
			}
		}
	}()

	return listenAndServe(ctx, mux, *listen, logf)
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

func codexDefaultSocket() (string, error) {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		var err error
		home, err = os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("finding Codex home: %w", err)
		}
		home = filepath.Join(home, ".codex")
	}
	return filepath.Join(home, "app-server-control", "app-server-control.sock"), nil
}

// newOpenCodeClient only gives a password to a directly watched URL
// (pid == 0). Auto-discovered endpoints may be same-user impostors; a bridge
// instead gets its own per-process token from the runtime directory.
func newOpenCodeClient(url string, pid int, password string) *opencode.Client {
	client := opencode.New(url)
	if pid == 0 {
		client.Password = password
		return client
	}
	client.TokenFunc = func() string {
		if port, tok, err := opencode.BridgeCredential(pid); err == nil && strings.HasSuffix(url, fmt.Sprintf(":%d", port)) {
			return tok
		}
		return ""
	}
	return client
}

// listenAndServe serves the API on two listeners:
//   - a Unix socket in the per-user runtime dir (mode 0700 dir, 0600 socket)
//     for the CLI, hooks and MCP: the filesystem is the authentication, and
//     no other user can squat it;
//   - optionally TCP loopback for clients that can't use a socket (the QML
//     widget), requiring a bearer token that is regenerated on every start
//     and written to a 0600 file only this user can read.
func listenAndServe(ctx context.Context, mux http.Handler, listen string, logf func(string, ...any)) error {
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

func status(args []string) error {
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError) // list, or its alias status
	addr := fs.String("addr", daemon.DefaultAddr(), "daemon address: unix:<socket> (default) or http://host:port (reads the token file)")
	asJSON := fs.Bool("json", false, "print raw JSON instead of a table")
	_ = fs.Parse(args)

	workflows, err := daemon.FetchWorkflows(context.Background(), *addr)
	if err != nil {
		return err
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(daemon.WorkflowList{Workflows: workflows})
	}
	if len(workflows) == 0 {
		fmt.Println("no workflows yet")
		return nil
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "STATUS\tTITLE\tWHERE\tID\tUPDATED\tMESSAGE")
	for _, w := range workflows {
		st := string(w.Status)
		if w.Stale {
			st += " (stale)"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", st, orDash(w.Title), tilde(w.Location), shortID(w.SourceID), age(w.UpdatedAt), w.Message)
	}
	return tw.Flush()
}

// changeLine describes a state change for the log: the source, its new
// status and the deciding rule. Agent-written text (the message and the
// workflow's title) is included only with -log-text: the journal is
// persistent, and that text can quote secrets an agent printed. The store
// holds it cleaned of control characters.
func changeLine(store *daemon.Store, id string, ev adapter.SourceEvent, rule string, withText bool) string {
	what := string(ev.Status)
	if ev.Gone {
		what = "gone"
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

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// tilde shortens a path under $HOME to ~/..., or "-" if unknown.
func tilde(p string) string {
	if p == "" {
		return "-"
	}
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, home) {
		return "~" + strings.TrimPrefix(p, home)
	}
	return p
}

// shortID keeps the distinguishing tail of a long source id.
func shortID(id string) string {
	if len(id) > 8 {
		return id[len(id)-8:]
	}
	return id
}

func age(t time.Time) string {
	d := time.Since(t).Round(time.Second)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds ago", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	default:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
}
