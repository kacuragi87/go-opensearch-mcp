// Package mcpserver assembles the MCP server: the mcp-go server value, the
// transport it is served over, and the health endpoints a container runtime
// probes.
package mcpserver

import (
	"net/http"
	"sync/atomic"
)

// Health is the readiness state of one server process. It is a per-Run instance
// so that two Run calls in one test binary cannot observe each other's flag; the
// zero value means "not ready", which is the state an unstarted process should
// report. It holds an atomic.Bool and must not be copied.
//
// It deliberately holds no client and no config. A readiness probe that asked
// the cluster would report "not ready" during an OpenSearch outage and get the
// pod restarted for a fault a restart cannot fix; whether this process has
// finished binding its listener is the only question it answers.
type Health struct {
	ready atomic.Bool
}

// SetReady publishes the transition to "serving". The HTTP path calls it after
// the listener is bound, so a 200 can never be observed before a connection
// would have succeeded; the stdio path has no listener and calls it at once.
func (h *Health) SetReady(ready bool) { h.ready.Store(ready) }

// Mux returns the probe routes on a fresh mux. A new mux per call keeps the
// health surface independent of whatever else a caller mounts, so the tests can
// use one without inheriting the streamable handler.
func (h *Health) Mux() *http.ServeMux {
	mux := http.NewServeMux()
	// Liveness answers "is the process running", so it stays 200 for any state
	// the process survives: a liveness probe that failed during startup would
	// restart the container instead of letting the readiness probe delay traffic.
	mux.HandleFunc("/health/liveness", func(w http.ResponseWriter, _ *http.Request) {
		writeHealth(w, http.StatusOK, "alive")
	})
	mux.HandleFunc("/health/readiness", func(w http.ResponseWriter, _ *http.Request) {
		if !h.ready.Load() {
			writeHealth(w, http.StatusServiceUnavailable, "not ready")
			return
		}
		writeHealth(w, http.StatusOK, "ready")
	})
	return mux
}

// writeHealth writes a plain-text body. The probes are read by orchestrators and
// by humans with curl, and neither benefits from a JSON envelope for one word.
func writeHealth(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}
