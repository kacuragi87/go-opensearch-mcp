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

// serveStdio serves the protocol on the process's own streams. Listen is used
// instead of ServeStdio because the latter takes no context and no streams — it
// hardcodes os.Stdin/os.Stdout and installs its own SIGINT/SIGTERM handler that
// would compete with the one main.go installed from signal.NotifyContext.
func (s *Server) serveStdio(ctx context.Context) error {
	// A stdio process has no listener to bind, so it is ready as soon as the
	// streams are resolved -- before the first read, not after Listen returns
	// (which only happens at EOF). Nothing can probe a readiness endpoint in this
	// mode anyway; the flag exists so both transports report the same shape.
	s.health.SetReady(true)

	err := mcpgo.NewStdioServer(s.mcp).Listen(ctx, os.Stdin, os.Stdout)
	// Listen reports cancellation as an error, but a cancelled context is how
	// main.go asks the server to stop — that is not a startup failure.
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

// serveHTTP serves the streamable protocol at /mcp next to the health probes
// and the metrics endpoint on one listener, so a single port carries what
// clients call, what an orchestrator probes, and what a scraper reads.
func (s *Server) serveHTTP(ctx context.Context) error {
	// Bind before serving and before reporting ready: a port conflict must be an
	// error from Run, not a process that looks alive and answers 503.
	//
	// JoinHostPort rather than string concatenation: config validation accepts any
	// non-empty host, and "::1" concatenated with a port yields "too many colons
	// in address", which names nothing the user can see in their config.
	ln, err := net.Listen("tcp", net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port)))
	if err != nil {
		return err
	}

	mux := s.health.Mux()
	// The handler is kept, not just mounted: StreamableHTTPServer.Shutdown closes
	// each session's done channel, and that is the only way a client-held GET
	// stream returns without the client hanging up. http.Server.Shutdown does not
	// cancel in-flight request contexts, so without this call a single attached
	// SSE stream makes every SIGTERM wait out the full grace and report a clean
	// shutdown as an error.
	handler := mcpgo.NewStreamableHTTPServer(s.mcp,
		// Stateless: this server holds no per-client state, so a request may land
		// on any process and a client need not pin a session to one pod.
		mcpgo.WithStateLess(true),
		mcpgo.WithStreamableHTTPLogger(s.log),
		// Off by default: a loopback bind behind a reverse proxy forwards a
		// non-loopback Host header, which the protection would 403. See spec.
		mcpgo.WithDisableLocalhostProtection(s.cfg.DisableLocalhostProtection),
	)
	mux.Handle("/mcp", handler)
	mux.Handle("/metrics", s.metrics.Handler())

	// No Addr: it is dead weight once a listener exists, and it invites a later
	// ListenAndServe that would bind a second time.
	srv := &http.Server{
		Handler: mux,
		// Bound the time a client may take to send request headers. Without it a
		// connection that opens and then says nothing is held for as long as it
		// likes, which is the classic slowloris shape (CWE-400). This is a
		// hardening measure, not a shutdown concern.
		ReadHeaderTimeout: 10 * time.Second,
		// Bound the time for the entire request (headers + body). A slow POST
		// body trickles data to hold the connection open; this caps it. The
		// largest legitimate tool call is a few KiB (search DSL), so 30s is
		// generous and safe.
		ReadTimeout: 30 * time.Second,
		// Bound idle keep-alive connections so they do not live forever and
		// leak file descriptors on a busy server.
		IdleTimeout: 120 * time.Second,
	}

	// Buffered so the serve goroutine can always report its outcome and exit,
	// even on the shutdown path where nothing may read it immediately.
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	s.health.SetReady(true)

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
