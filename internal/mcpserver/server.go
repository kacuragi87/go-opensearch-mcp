// Package mcpserver assembles the MCP server: the mcp-go server value, the
// transport it is served over, and the health endpoints a container runtime
// probes. It owns its own Config — it never sees the process-wide config.Config,
// because the CLI maps the global value onto this type at assembly time and a
// package must not silently grow a dependency on keys it never reads.
package mcpserver

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/kacuragi87/go-opensearch-mcp/internal/buildinfo"
	"github.com/kacuragi87/go-opensearch-mcp/internal/mcpserver/hooks"
	"github.com/kacuragi87/go-opensearch-mcp/internal/metrics"
	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// Config is what this package reads. It never sees the process-wide
// config.Config: the CLI maps the global value onto this type at assembly time.
type Config struct {
	Transport string // "stdio" | "http"
	Host      string
	Port      int
	// DisableLocalhostProtection maps to mcpgo.WithDisableLocalhostProtection
	// on the HTTP transport: turns off the DNS-rebinding protection (403) for
	// reverse-proxy deployments.
	DisableLocalhostProtection bool
	// Tools carries the tool-visibility policy (overrides, per-tool limits)
	// that tools.Register threads down to the domain packages.
	Tools tools.Config
	// Version is the cluster version the startup probe read; the
	// registration-time gate drops tools whose MinVersion exceeds it. Nil —
	// the probe failed or was never run — skips the gate (fail-open).
	Version *client.Version
}

// Server is the whole web surface: the mcp-go server, the health probes, the
// metric set, and the transport that serves them. One value holds the state the
// free-function form threaded through parameters, so a second Run in one test
// binary cannot observe the first's flags.
type Server struct {
	cfg     Config
	log     *slog.Logger
	mcp     *mcpgo.MCPServer
	health  *Health
	metrics *metrics.Metrics
}

// New builds the MCP server and registers the tools this build ships: one
// construction site, so Run never has to reopen a value it already holds and
// there is exactly one place where capabilities are added and one list of
// tools to reason about.
//
// The import is aliased mcpgo because this package is itself named mcpserver:
// calling mcpserver.NewMCPServer inside package mcpserver reads like a self-call.
func New(cfg Config, log *slog.Logger, client *client.Client) *Server {
	m := metrics.New()
	s := mcpgo.NewMCPServer(
		"mcp-opensearch",
		buildinfo.Version,
		// Tools are registered at construction, never at runtime, so
		// listChanged stays false and no tools/listChanged notification is ever
		// sent; a client that lists once at startup sees the full set.
		mcpgo.WithToolCapabilities(false),
		// Recovery keeps a panicking tool handler from taking the session with
		// it. It wraps handlers, not the transport.
		mcpgo.WithRecovery(),
		// WithLogging is what makes logging/setLevel answer {} instead of
		// -32601: clients send it as a separate request after initialize, and a
		// refusal there is a capability mismatch they did not ask for.
		mcpgo.WithLogging(),
		// Route the library's own records through the configured logger rather
		// than letting it fall back to slog.Default(), which ignores --log-level
		// and --log-format. nil is safe: the library treats it as "no request
		// logger" instead of installing a default.
		mcpgo.WithLogger(log),
		// The hooks aggregate (metric counters + tool-call log records) is built
		// by the hooks package and wired here; the same metric set is served at
		// /metrics by the HTTP transport.
		mcpgo.WithHooks(hooks.New(m, log)),
	)
	// The GenericApi runtime write gate calls this for every blocked write
	// method; the gate only ever passes POST/PUT/DELETE/PATCH, a closed set,
	// so the label value needs no sanitisation.
	onWriteBlocked := func(method string) {
		m.Count(fmt.Sprintf(`mcp_opensearch_write_blocked_total{method="%s"}`, method))
	}
	tools.Register(s, client, cfg.Tools, onWriteBlocked, cfg.Version)
	return &Server{cfg: cfg, log: log, mcp: s, health: &Health{}, metrics: m}
}

// Run serves the MCP server over the configured transport and blocks until ctx
// is cancelled or the transport fails. A cancelled context is the normal
// shutdown path, so it returns nil; only a startup or serve failure is an error.
func (s *Server) Run(ctx context.Context) error {
	switch s.cfg.Transport {
	case "stdio":
		return s.serveStdio(ctx)
	case "http":
		return s.serveHTTP(ctx)
	default:
		// Unreachable through the CLI -- config.Validate rejects the same value
		// first -- but Run is also called directly, and a transport with no
		// implementation is a programming error worth naming rather than a
		// silent no-op. Wording matches validate.go so the two never disagree.
		return fmt.Errorf("unknown transport %q: want stdio or http", s.cfg.Transport)
	}
}
