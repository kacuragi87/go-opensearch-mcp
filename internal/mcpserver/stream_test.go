package mcpserver

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/kacuragi87/go-opensearch-mcp/internal/config"
	"github.com/kacuragi87/go-opensearch-mcp/internal/logging"
)

// TestHTTPTransportShutsDownWithAnOpenStream pins the case the plain happy-path
// test cannot see: a client that is attached to the notification stream when the
// process is asked to stop.
//
// http.Server.Shutdown does not cancel in-flight request contexts, so it waits
// for this handler to return. The handler returns only when the client hangs up
// or the session's done channel closes, and only the streamable handler's own
// Shutdown closes it. Without that call a routine SIGTERM spends the whole grace
// and ends as an error, which is why this test asserts nil rather than "eventually
// stops".
func TestHTTPTransportShutsDownWithAnOpenStream(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	cfg := config.Defaults()
	cfg.Server.Transport = "http"
	cfg.Server.Host, cfg.Server.Port = "127.0.0.1", portOf(t, addr)

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() { done <- Run(ctx, Deps{Config: cfg, Log: logging.New(nil, "error", "text")}) }()

	tr := &http.Transport{}
	t.Cleanup(tr.CloseIdleConnections)
	client := &http.Client{Transport: tr}
	base := "http://" + addr

	waitFor(t, 2*time.Second, func() bool {
		resp, err := client.Get(base + "/health/readiness")
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	})

	// A listening stream is a GET that stays open. No timeout on the client, so
	// it really does stay attached until the server ends it.
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, base+"/mcp", nil)
	if err != nil {
		t.Fatalf("build GET: %v", err)
	}
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Mcp-Protocol-Version", "2025-03-26")

	streamClient := &http.Client{Transport: &http.Transport{}}
	streamResp, err := streamClient.Do(req)
	if err != nil {
		t.Fatalf("open stream: %v", err)
	}
	defer streamResp.Body.Close()
	if streamResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /mcp status = %d; want 200", streamResp.StatusCode)
	}
	// The handler writes headers and flushes before entering its loop, so a
	// returned response means the stream is registered and held.
	if ct := streamResp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("GET /mcp Content-Type = %q; want text/event-stream", ct)
	}

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run returned %v; a client on the notification stream is a normal shutdown", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not shut down with a client attached to the stream")
	}
}
