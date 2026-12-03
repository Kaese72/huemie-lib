// Package health serves Kubernetes probe endpoints on their own port, apart
// from a service's API (no auth middleware, not reachable through the
// Service or the ingress unless a port is added for it):
//
//   - /livez answers 200 as long as the process serves HTTP. It deliberately
//     checks no dependencies: restarting a pod does not bring MariaDB back,
//     and database/sql reconnects on its own once it is.
//   - /readyz runs every check and answers 503 if any fails, so the pod is
//     taken out of its Service while e.g. MariaDB is down and put back once it
//     recovers, without a restart.
package health

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	log "github.com/Kaese72/huemie-lib/logging"
)

// DefaultAddr is where services serve their probes.
const DefaultAddr = ":8090"

// Check reports whether a dependency is usable; nil means healthy.
type Check func(ctx context.Context) error

// DB checks a database/sql pool by pinging it, which opens a connection if
// the pool has none.
func DB(db *sql.DB) Check {
	return db.PingContext
}

// Handler serves /livez and /readyz.
func Handler(checks map[string]Check) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/livez", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		failures := map[string]string{}
		for name, check := range checks {
			if err := check(ctx); err != nil {
				failures[name] = err.Error()
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if len(failures) > 0 {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ready": len(failures) == 0, "failures": failures})
	})
	return mux
}

// Serve starts the probe server on addr in the background. A failure to
// listen is logged, not fatal; the probes then fail and Kubernetes restarts
// the pod.
func Serve(addr string, checks map[string]Check) {
	go func() {
		if err := http.ListenAndServe(addr, Handler(checks)); err != nil {
			log.Error(fmt.Sprintf("health server on %s stopped: %s", addr, err.Error()), map[string]interface{}{})
		}
	}()
}
