package mcpserver

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	mcpgo "github.com/mark3labs/mcp-go/server"
)

// shutdownGrace bounds a graceful HTTP shutdown. It is long enough for an
// in-flight tool call to finish and short enough that a stuck client cannot
// delay SIGTERM past a typical orchestrator's termination grace period.
const shutdownGrace = 5 * time.Second

// Run serves the MCP server over the configured transport and blocks until ctx
// is cancelled or the transport fails. A cancelled context is the normal
// shutdown path, so it returns nil; only a startup or serve failure is an error.
//
// The Health is created here, per call, and handed to whichever path runs: a
// package-level readiness flag would make two Run calls in one test binary
// interfere and would pin the outcome of -race runs to test order.
func Run(ctx context.Context, deps Deps) error {
	s := New(deps)
	health := &Health{}

	switch deps.Config.Server.Transport {
	case "stdio":
		return runStdio(ctx, s, health, deps)
	case "http":
		return runHTTP(ctx, s, health, deps)
	default:
		return fmt.Errorf("unknown transport %q: use stdio or http", deps.Config.Server.Transport)
	}
}

// runStdio serves the protocol on the process's own streams. Listen is used
// instead of ServeStdio because the latter takes no context and no streams — it
// hardcodes os.Stdin/os.Stdout and installs its own SIGINT/SIGTERM handler that
// would compete with the one fang installed from cmd.Context().
func runStdio(ctx context.Context, s *mcpgo.MCPServer, health *Health, deps Deps) error {
	in, out := deps.In, deps.Out
	if in == nil {
		in = os.Stdin
	}
	if out == nil {
		out = os.Stdout
	}

	// A stdio process is up by definition once Listen is called: there is no
	// listener to bind, and nothing can probe a readiness endpoint anyway.
	health.SetReady(true)

	err := mcpgo.NewStdioServer(s).Listen(ctx, in, out)
	// Listen reports cancellation as an error, but a cancelled context is how
	// fang asks the server to stop — that is not a startup failure.
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

// runHTTP serves the streamable protocol at /mcp next to the health probes on
// one listener, so a single port carries both what clients call and what an
// orchestrator probes.
func runHTTP(ctx context.Context, s *mcpgo.MCPServer, health *Health, deps Deps) error {
	cfg := deps.Config.Server

	// Bind before serving and before reporting ready: a port conflict must be an
	// error from Run, not a process that looks alive and answers 503.
	ln, err := net.Listen("tcp", cfg.Host+":"+strconv.Itoa(cfg.Port))
	if err != nil {
		return err
	}

	mux := health.Mux()
	mux.Handle("/mcp", mcpgo.NewStreamableHTTPServer(s,
		mcpgo.WithEndpointPath("/mcp"),
		// Stateless: this server holds no per-client state, so a request may land
		// on any process and a client need not pin a session to one pod.
		mcpgo.WithStateLess(true),
	))

	// No Addr: it is dead weight once a listener exists, and it invites a later
	// ListenAndServe that would bind a second time.
	srv := &http.Server{Handler: mux}

	// Buffered so the serve goroutine can always report its outcome and exit,
	// even on the shutdown path where nothing may read it immediately.
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	health.SetReady(true)

	select {
	case <-ctx.Done():
	case err := <-serveErr:
		// Shutdown makes Serve return ErrServerClosed; anything else here is a
		// genuine serve failure, and returning it verbatim is the point.
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		// The grace elapsed with a request still in flight. Reporting it is the
		// honest outcome: the caller exits non-zero, so whoever sent SIGTERM
		// learns the drain was truncated instead of seeing a clean exit over a
		// half-served response. Note net/http waits a hard-coded five seconds
		// for a connection a client opened and then never used before it
		// considers it idle (golang/go#22682); a client that hangs up when it is
		// done never reaches this branch, and one that vanishes mid-handshake
		// cannot hold the process past the grace.
		return fmt.Errorf("http shutdown: %w", err)
	}
	select {
	case err := <-serveErr: // drain, so the goroutine does not leak
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-shutdownCtx.Done():
	}
	return nil
}
