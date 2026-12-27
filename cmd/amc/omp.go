package main

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/rgolangh/agent-mission-control/internal/daemon"
	"github.com/rgolangh/agent-mission-control/internal/omp"
)

// ompHooks ingests omp events posted by the amc extension
// (integrations/omp/amc.mjs), the same shape as claudeHooks.
func ompHooks(ctx context.Context, store *daemon.Store, oc *omp.Adapter, logf func(string, ...any), logText bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var p omp.Payload
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&p); err != nil {
			http.Error(w, "bad hook payload", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		if p.SessionKey == "" {
			return
		}
		id := omp.Name + ":" + p.SessionKey
		if store.Touch(id, time.Now()) {
			logf("%s resumed after being flagged as hung", id)
		}
		ev, ok := oc.Normalize(p, time.Now())
		if !ok {
			return
		}
		rule := ""
		if ev.TurnEnded {
			if v, err := daemon.JudgeTurn(ctx, oc, &ev); err != nil {
				logf("%s reading last turn: %v", id, err)
			} else {
				rule = "  (rule: " + v.Rule + ")"
			}
		}
		changed := store.Apply(ev)
		store.Bind(id, nil, omp.Name) // read-only: no responder
		if changed {
			logf("%s", changeLine(store, id, ev, rule, logText))
		}
	}
}
