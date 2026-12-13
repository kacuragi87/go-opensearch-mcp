// Package metrics is the metric surface: one Metrics value per server that the
// hooks in internal/mcpserver/hooks feed and the /metrics handler serves, with
// the process metrics appended. mcpserver.New constructs the only instance in
// production, so a test binary that builds two servers never shares counters.
// It takes no configuration at all (package-owned-config rule: a package that
// needs a new setting grows its own Config; this one needs none).
//
// This package owns the set and the exposition, not what gets counted: the
// counter names, label shapes and hook wiring live in internal/mcpserver/hooks,
// so the metric logic does not leak mcp-go types into here.
package metrics

import (
	"net/http"

	vm "github.com/VictoriaMetrics/metrics"
)

// Metrics is the metric set of one server. The hooks write to it through
// Count, Handler reads from it; nothing else touches it.
type Metrics struct {
	set *vm.Set
}

// New builds a fresh, empty metric set. Production code calls it exactly once,
// in mcpserver.New; tests call it per case to start from empty counters.
func New() *Metrics {
	return &Metrics{set: vm.NewSet()}
}

// Handler serves the /metrics body: the set's Prometheus text followed by the
// process metrics, mirroring the reference's /metrics body.
func (m *Metrics) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		m.set.WritePrometheus(w)
		vm.WriteProcessMetrics(w)
	})
}

// Count increments the named counter. The name carries the labels in the
// Prometheus exposition form (`name{label="value"}`); the caller builds it, so
// this package stays free of the label contract.
func (m *Metrics) Count(name string) {
	m.set.GetOrCreateCounter(name).Inc()
}
