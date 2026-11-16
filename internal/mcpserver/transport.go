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
		// Unreachable through the CLI -- config.Validate rejects the same value
		// first -- but Run is also called directly, and a transport with no
		// implementation is a programming error worth naming rather than a
		// silent no-op. Wording matches validate.go so the two never disagree.
		return fmt.Errorf("unknown transport %q: want stdio or http", deps.Config.Server.Transport)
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

	// A stdio process has no listener to bind, so it is ready as soon as the
	// streams are resolved -- before the first read, not after Listen returns
	// (which only happens at EOF). Nothing can probe a readiness endpoint in this
	// mode anyway; the flag exists so both transports report the same shape.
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
	//
	// JoinHostPort rather than string concatenation: config validation accepts any
	// non-empty host, and "::1" concatenated with a port yields "too many colons
	// in address", which names nothing the user can see in their config.
	ln, err := net.Listen("tcp", net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)))
	if err != nil {
		return err
	}

	mux := health.Mux()
	// The handler is kept, not just mounted: StreamableHTTPServer.Shutdown closes
	// each session's done channel, and that is the only way a client-held GET
	// stream returns without the client hanging up. http.Server.Shutdown does not
	// cancel in-flight request contexts, so without this call a single attached
	// SSE stream makes every SIGTERM wait out the full grace and report a clean
	// shutdown as an error.
	handler := mcpgo.NewStreamableHTTPServer(s,
		// Stateless: this server holds no per-client state, so a request may land
		// on any process and a client need not pin a session to one pod.
		mcpgo.WithStateLess(true),
		mcpgo.WithStreamableHTTPLogger(deps.Log),
	)
	mux.Handle("/mcp", handler)

	// No Addr: it is dead weight once a listener exists, and it invites a later
	// ListenAndServe that would bind a second time.
	srv := &http.Server{
		Handler: mux,
		// Bound the time a client may take to send request headers. Without it a
		// connection that opens and then says nothing is held for as long as it
		// likes, which is the classic slowloris shape (CWE-400). This is a
		// hardening measure, not a shutdown concern.
		ReadHeaderTimeout: 10 * time.Second,
	}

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

	// Release the listening streams first, then let in-flight requests finish.
	// The order matters and is safe in this direction: CloseSessions only closes
	// each session's done channel, so a tool call already running still completes
	// and srv.Shutdown waits for it. Reversing the two would make srv.Shutdown
	// block on the listening streams until the grace expired.
	if err := handler.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("http shutdown: %w", err)
	}
	if err := srv.Shutdown(shutdownCtx); err != nil {
		// The grace elapsed with a request still in flight. Reporting it is the
		// honest outcome: the caller exits non-zero, so whoever sent SIGTERM
		// learns the drain was truncated instead of seeing a clean exit over a
		// half-served response.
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
