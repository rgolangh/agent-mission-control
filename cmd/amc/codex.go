// codex.go wires Codex: one client of a shared app-server Unix socket, given
// with -codex-socket or found at its default path by -discover.

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/rgolangh/agent-mission-control/internal/codex"
)

// runCodex watches socket if set; otherwise, with discover, it waits for
// the default socket to appear and then watches that.
func (s *server) runCodex(socket, defaultSocket string, discover bool, every time.Duration) {
	if socket != "" {
		go codex.New(socket, s.store, s.logf).Run(s.ctx)
		s.logf("watching Codex at %s", socket)
		return
	}
	if !discover {
		return
	}
	go func() {
		tick := time.NewTicker(every)
		defer tick.Stop()
		for {
			if info, err := os.Stat(defaultSocket); err == nil && info.Mode()&os.ModeSocket != 0 {
				s.logf("discovered Codex app-server at %s", defaultSocket)
				codex.New(defaultSocket, s.store, s.logf).Run(s.ctx)
				return
			}
			select {
			case <-s.ctx.Done():
				return
			case <-tick.C:
			}
		}
	}()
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
