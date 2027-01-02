// opencode.go wires OpenCode: one SSE subscription per server, given with
// -opencode or found by -discover.

package main

import (
	"context"
	"fmt"
	neturl "net/url"
	"strconv"
	"strings"
	"time"

	"github.com/rgolangh/agent-mission-control/internal/adapter"
	"github.com/rgolangh/agent-mission-control/internal/daemon"
	"github.com/rgolangh/agent-mission-control/internal/discovery"
	"github.com/rgolangh/agent-mission-control/internal/opencode"
	"github.com/rgolangh/agent-mission-control/internal/procs"
)

// staleness is how long the /event stream may stay silent before the
// client reconnects (it can accept the connection and stop forwarding).
const staleness = 45 * time.Second

type openCodeConfig struct {
	servers       []string // explicit -opencode URLs
	password      string   // for the explicit URLs only
	discover      bool
	discoverEvery time.Duration
	idleAfter     time.Duration // remove completed workflows after this (0 keeps them)
}

func (s *server) runOpenCode(cfg openCodeConfig) {
	explicit := map[string]bool{}
	for _, url := range cfg.servers {
		explicit[discovery.Canonical(url)] = true
		go s.watchOpenCode(s.ctx, newOpenCodeClient(url, 0, cfg.password), url, 0)
		s.logf("watching OpenCode at %s", url)
	}
	if cfg.discover {
		go s.discoverOpenCode(cfg, explicit)
		s.logf("discovering OpenCode servers every %s", cfg.discoverEvery)
	}
	// OpenCode has no per-session "client attached" signal, so finished
	// sessions would otherwise pile up while their server keeps running.
	if cfg.idleAfter > 0 {
		go s.every(time.Minute, func(now time.Time) {
			for _, id := range s.store.PruneIdle("opencode", now, cfg.idleAfter) {
				s.logf("%s expired completed workflow after %s idle", id, cfg.idleAfter)
			}
		})
	}
}

// watchOpenCode runs one OpenCode adapter until ctx is cancelled, with an
// already-built client (the v2 service is attached with its own password,
// not the bridge token). pid is the server's process when discovery found
// it (0 for -opencode URLs).
func (s *server) watchOpenCode(ctx context.Context, client *opencode.Client, url string, pid int) {
	onEvent := func(env opencode.Envelope) {
		if sid := opencode.SessionOf(env); sid != "" {
			live := s.store.WorkflowFor(adapter.SourceEvent{Adapter: "opencode", SourceID: sid})
			if s.store.Touch(live, time.Now()) {
				s.logf("%s resumed after being flagged as hung", live)
			}
		}
		ev, ok := opencode.Normalize(env)
		if !ok {
			return
		}
		ev.PID = pid
		id := s.store.WorkflowFor(ev) // a subagent's events belong to its parent's workflow
		rule := ""
		// A subagent's turn ending is not the workflow's: its idle is dropped anyway.
		if ev.TurnEnded && id == daemon.WorkflowID(ev) {
			rule = s.judge(client, &ev, id)
		}
		changed := s.store.Apply(ev)
		s.store.Bind(id, client, url) // answer/send route back through this server
		if changed {
			s.logf("%s", changeLine(s.store, daemon.WorkflowID(ev), ev, rule, s.logText))
		} else if ev.SourceID == "" {
			s.logf("ignored unattributed event (%s)", ev.Status)
		}
	}
	client.SubscribeWithHooks(ctx, staleness, opencode.Hooks{
		OnEvent:      onEvent,
		OnLog:        func(msg string) { s.logf("%s: %s", url, msg) },
		OnSyncStart:  func() { s.store.BeginSync(url) },
		OnSynced:     func() { s.store.EndSync(url, time.Now()) },
		OnDisconnect: func() { s.store.MarkStale(url, "lost connection to OpenCode at "+url) },
	})
	// Only reached when ctx is cancelled: discovery saw the server go away.
	s.store.MarkStale(url, "OpenCode at "+url+" went away")
}

// discoverOpenCode watches for local OpenCode servers and runs an adapter
// per endpoint for as long as it is there.
func (s *server) discoverOpenCode(cfg openCodeConfig, explicit map[string]bool) {
	active := map[string]context.CancelFunc{} // by discovery.Endpoint.Key()
	start := func(ep discovery.Endpoint, client *opencode.Client) context.Context {
		wctx, cancel := context.WithCancel(s.ctx)
		active[ep.Key()] = cancel
		go s.watchOpenCode(wctx, client, ep.URL, ep.PID)
		return wctx
	}
	for ch := range discovery.New().Watch(s.ctx, cfg.discoverEvery) {
		ep := ch.Endpoint
		switch ch.Kind {
		case discovery.Added:
			if explicit[discovery.Canonical(ep.URL)] {
				continue // already covered by -opencode
			}
			if ep.API == 2 {
				// The v2 shared service: attach with its own password, but
				// only after it proves it is the process behind the port (a
				// same-user impostor must not get the password).
				pw, err := opencode.ServicePassword()
				if err != nil {
					s.logf("found OpenCode v2 at %s (pid %d) but cannot read its service password: %v", ep.URL, ep.PID, err)
					continue
				}
				if !opencode.VerifyService(s.ctx, ep.URL, pw, ep.PID) {
					s.logf("found OpenCode v2 at %s (pid %d) but it did not verify as that process; not watching", ep.URL, ep.PID)
					continue
				}
				s.logf("discovered OpenCode v2 service at %s (pid %d)", ep.URL, ep.PID)
				client := opencode.New(ep.URL)
				client.Password, client.API = pw, 2
				go s.attachOpenCodeClients(start(ep, client), ep, cfg.discoverEvery)
				continue
			}
			if ep.AuthRequired {
				s.logf("found password-protected OpenCode at %s (pid %d); not sending credentials during discovery, configure it explicitly with -opencode", ep.URL, ep.PID)
				continue
			}
			s.logf("discovered OpenCode %s at %s (pid %d)", ep.Version, ep.URL, ep.PID)
			start(ep, newOpenCodeClient(ep.URL, ep.PID, cfg.password))
		case discovery.Removed:
			cancel, ok := active[ep.Key()]
			if !ok {
				continue
			}
			cancel()
			delete(active, ep.Key())
			s.logf("OpenCode at %s (pid %d) went away; stopped watching", ep.URL, ep.PID)
			if !procs.Alive(ep.PID) {
				// The process exited (tab closed): its sessions are over, not
				// just unreachable. Wait for watch to mark them stale first,
				// so the drop wins.
				go func(url string) {
					time.Sleep(time.Second)
					if n := s.store.DropOrigin(url); n > 0 {
						s.logf("dropped %d workflow(s) of exited OpenCode at %s", n, url)
					}
				}(ep.URL)
			}
		}
	}
}

// attachOpenCodeClients keeps the v2 service's workflows pointed at the TUIs
// they are open in: the service itself runs under the service manager, so
// its ancestry has no terminal for a UI to focus (issue #31).
func (s *server) attachOpenCodeClients(ctx context.Context, ep discovery.Endpoint, every time.Duration) {
	u, err := neturl.Parse(ep.URL)
	if err != nil {
		return
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil {
		return
	}
	scanner := discovery.New()
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		clients := scanner.Clients(ep.PID, uint16(port))
		s.store.AttachClients(ep.URL, func(sid, dir string) int {
			return discovery.ClientFor(clients, sid, dir)
		})
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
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
