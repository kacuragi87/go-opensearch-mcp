package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kacuragi87/go-opensearch-mcp/internal/config"
	"github.com/kacuragi87/go-opensearch-mcp/internal/logging"
	"github.com/kacuragi87/go-opensearch-mcp/internal/opensearch"
)

func TestHTTPTransportServesMCPAndHealth(t *testing.T) {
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
	// Registered before the goroutine starts: if any Fatal below fires, the test
	// must not leave Run serving for the rest of the binary's life.
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() { done <- Run(ctx, Deps{Config: cfg, Log: logging.New(nil, "error", "text")}) }()

	// A dedicated transport, not http.DefaultClient, so the connections this test
	// opens are the ones it can close. Both requests share it, which means the
	// POST reuses the keep-alive connection the readiness poll left behind.
	tr := &http.Transport{}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr}

	base := "http://" + addr
	// Poll readiness, not liveness: liveness answers 200 regardless of the ready
	// flag, so polling it would let this test pass even if runHTTP never called
	// SetReady(true). Readiness is the probe that actually changes.
	waitFor(t, 2*time.Second, func() bool {
		resp, err := client.Get(base + "/health/readiness")
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	})

	resp, err := client.Post(base+"/mcp", "application/json",
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}`))
	if err != nil {
		t.Fatalf("post /mcp: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /mcp status = %d; want 200", resp.StatusCode)
	}

	// Decode the frame rather than trusting the status code. A mux with any 200
	// handler at /mcp would satisfy a status-only assertion; the server name is
	// what proves an mcp-go server answers on this path.
	var init struct {
		JSONRPC string `json:"jsonrpc"`
		ID      int    `json:"id"`
		Result  struct {
			ServerInfo struct {
				Name string `json:"name"`
			} `json:"serverInfo"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&init); err != nil {
		t.Fatalf("decode initialize response: %v", err)
	}
	if init.JSONRPC != "2.0" || init.ID != 1 {
		t.Errorf("initialize frame = %+v; want jsonrpc 2.0, id 1", init)
	}
	if init.Result.ServerInfo.Name != "mcp-opensearch" {
		t.Errorf("serverInfo.name = %q; want mcp-opensearch", init.Result.ServerInfo.Name)
	}

	// A second request over the same listener: tools/list must name the
	// registered tools, not error and not be a missing field. Both requests go
	// to one addr, so this also pins that /mcp and /health share a listener.
	toolsResp, err := client.Post(base+"/mcp", "application/json",
		strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`))
	if err != nil {
		t.Fatalf("post tools/list: %v", err)
	}
	defer toolsResp.Body.Close()
	var tools struct {
		Result struct {
			Tools *[]json.RawMessage `json:"tools"`
		} `json:"result"`
	}
	if err := json.NewDecoder(toolsResp.Body).Decode(&tools); err != nil {
		t.Fatalf("decode tools/list response: %v", err)
	}
	if tools.Result.Tools == nil {
		t.Fatal("tools/list result has no tools field")
	}
	if len(*tools.Result.Tools) != 1 {
		t.Errorf("tools/list returned %d tools; want 1 (ListIndexTool)", len(*tools.Result.Tools))
	}

	// Close this side's idle connections before asking the server to stop. A
	// pooled keep-alive connection that the server has accepted but that is not
	// carrying a request is indistinguishable, from inside net/http, from a
	// client that dialled and went silent: Server.Shutdown waits a hard-coded
	// five seconds for such a connection before closing it (golang/go#22682),
	// which is the whole of shutdownGrace. Leaving it to the server makes the
	// shutdown path race that constant; hanging up first is what a real client
	// does when it is done, and it is the only side that knows it is done.
	tr.CloseIdleConnections()

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run returned %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not shut down after cancel")
	}
}

// TestHTTPTransportReportsPortConflict pins "bind before ready": with the port
// already taken, Run must fail rather than serve a 503 behind a process that
// looks alive. The listener stays open for the duration, which is the whole
// point -- the happy-path test closes its listener first and so can never
// observe this.
func TestHTTPTransportReportsPortConflict(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	addr := ln.Addr().String()

	cfg := config.Defaults()
	cfg.Server.Transport = "http"
	cfg.Server.Host, cfg.Server.Port = "127.0.0.1", portOf(t, addr)

	err = Run(context.Background(), Deps{Config: cfg, Log: logging.New(nil, "error", "text")})
	if err == nil {
		t.Fatal("Run bound a port that was already in use; want an error")
	}
}

func TestUnknownTransportIsAnError(t *testing.T) {
	cfg := config.Defaults()
	cfg.Server.Transport = "carrier-pigeon"

	err := Run(context.Background(), Deps{Config: cfg, Log: logging.New(nil, "error", "text")})
	if err == nil {
		t.Fatal("expected error for unknown transport")
	}
}

// portOf extracts the port from a host:port address that net.Listen handed out,
// so the server binds a port the test has just seen be free.
func portOf(t *testing.T, addr string) int {
	t.Helper()
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("split %q: %v", addr, err)
	}
	n, err := strconv.Atoi(port)
	if err != nil {
		t.Fatalf("port %q: %v", port, err)
	}
	return n
}

// waitFor polls until ok reports true, and fails the test on timeout. A ticker
// rather than a fixed sleep: the gap between "Run returned" and "the listener
// accepts" is scheduler-dependent, so a sleep long enough to be reliable on a
// loaded CI box would dominate the suite's runtime.
func waitFor(t *testing.T, timeout time.Duration, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		if ok() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("condition not met within %s", timeout)
		}
		<-ticker.C
	}
}

// closedPortURL returns the base URL of a port that was free a moment ago: a
// listener is opened and closed, so a dial to the port is refused rather than
// timing out. Refused is the fastest unreachable cluster a hermetic test can
// name, and it cannot be a real OpenSearch the developer happens to run.
func closedPortURL(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return "http://" + addr
}

// unreachableClient builds a client whose only node is a closed port and whose
// timeout is far below the 30s default, so discovery fails at the dial instead
// of waiting.
func unreachableClient(t *testing.T) *opensearch.Client {
	t.Helper()
	cfg := config.Defaults().OpenSearch
	cfg.URL = []string{closedPortURL(t)}
	cfg.Timeout = config.Duration(200 * time.Millisecond)
	c, err := opensearch.New(cfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

// TestStartDiscoveryNilClientIsNoop pins the nil-Client contract at the helper
// itself: discovery configured on with no client must return without touching
// anything — no panic, no log line. The guard lives here rather than only at the
// call sites, so a direct call cannot assume the caller already checked.
func TestStartDiscoveryNilClientIsNoop(t *testing.T) {
	cfg := config.Defaults()
	cfg.OpenSearch.DiscoverNodes = true

	var buf bytes.Buffer
	startDiscovery(context.Background(), Deps{Config: cfg, Log: logging.New(&buf, "debug", "text")})
	if buf.String() != "" {
		t.Errorf("log = %q; want nothing from a nil client", buf.String())
	}
}

// TestStartDiscoveryFailureIsLoggedAndSwallowed pins the failure contract: an
// unreachable cluster produces one log line and nothing else. "Swallowed" is
// proven by the call simply completing — the helper has no error return — and
// the line is proven to go through deps.Log rather than any global logger.
func TestStartDiscoveryFailureIsLoggedAndSwallowed(t *testing.T) {
	cfg := config.Defaults()
	cfg.OpenSearch.DiscoverNodes = true

	var buf bytes.Buffer
	startDiscovery(context.Background(), Deps{Config: cfg, Log: logging.New(&buf, "debug", "text"), Client: unreachableClient(t)})
	if !strings.Contains(buf.String(), "node discovery failed") {
		t.Errorf("log = %q; want the discovery failure", buf.String())
	}

	// A nil Log means the failure is invisible, not written somewhere the
	// operator did not configure and not a panic.
	startDiscovery(context.Background(), Deps{Config: cfg, Client: unreachableClient(t)})
}

// TestStartDiscoverySuccessLogsNodeList pins the success half of the helper:
// the node list the client now uses reaches deps.Log, which is how an operator
// who turned discovery on learns it worked.
func TestStartDiscoverySuccessLogsNodeList(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_nodes/http" {
			t.Errorf("path = %q; want /_nodes/http", r.URL.Path)
		}
		fmt.Fprint(w, `{"nodes":{"n1":{"http":{"publish_address":"10.0.0.1:9200"}}}}`)
	}))
	defer srv.Close()

	osCfg := config.Defaults().OpenSearch
	osCfg.URL = []string{srv.URL}
	osCfg.Timeout = config.Duration(5 * time.Second)
	client, err := opensearch.New(osCfg, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer client.Close()

	cfg := config.Defaults()
	cfg.OpenSearch.DiscoverNodes = true

	var buf bytes.Buffer
	startDiscovery(context.Background(), Deps{Config: cfg, Log: logging.New(&buf, "debug", "text"), Client: client})

	text := buf.String()
	if !strings.Contains(text, "node discovery") || !strings.Contains(text, "10.0.0.1:9200") {
		t.Errorf("log = %q; want the discovered node list", text)
	}
}

// TestRunHTTPWithDiscoveryFailureStaysReadyAndServesToolsList pins the startup
// contract for discovery against a cluster that is not (yet) there: the failure
// is a log line, not a startup error. Readiness flips before discovery runs and
// must not flip back after it fails, and tools/list answers while the process
// is alive.
func TestRunHTTPWithDiscoveryFailureStaysReadyAndServesToolsList(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	cfg := config.Defaults()
	cfg.Server.Transport = "http"
	cfg.Server.Host, cfg.Server.Port = "127.0.0.1", portOf(t, addr)
	cfg.OpenSearch.DiscoverNodes = true

	var logBuf bytes.Buffer
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, Deps{Config: cfg, Log: logging.New(&logBuf, "debug", "text"), Client: unreachableClient(t)})
	}()

	tr := &http.Transport{}
	defer tr.CloseIdleConnections()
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

	// The second readiness check is the "does not flip" half: it runs after
	// discovery has had time to fail, and a failure that demoted the flag would
	// make an orchestrator restart the process for a cluster outage — the fault
	// a restart cannot fix.
	ready := func() bool {
		resp, err := client.Get(base + "/health/readiness")
		if err != nil {
			return false
		}
		defer resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}

	resp, err := client.Post(base+"/mcp", "application/json",
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	if err != nil {
		t.Fatalf("post tools/list: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /mcp status = %d; want 200", resp.StatusCode)
	}
	var tools struct {
		Result struct {
			Tools *[]json.RawMessage `json:"tools"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tools); err != nil {
		t.Fatalf("decode tools/list response: %v", err)
	}
	if tools.Result.Tools == nil {
		t.Fatal("tools/list result has no tools field")
	}
	if len(*tools.Result.Tools) != 1 {
		t.Errorf("tools/list returned %d tools; want 1 (ListIndexTool)", len(*tools.Result.Tools))
	}

	if !ready() {
		t.Error("readiness is not 200 after discovery failed; want it to stay ready")
	}

	tr.CloseIdleConnections()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run returned %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not shut down after cancel")
	}

	if !strings.Contains(logBuf.String(), "node discovery failed") {
		t.Errorf("log = %q; want the discovery failure", logBuf.String())
	}
}

// TestRunStdioWithDiscoveryFailureStillServesToolsList is the stdio half of the
// same contract: over stdio the readiness flag is not probeable, so the pinning
// evidence is that the session starts at all — discovery runs before the first
// read, and its failure must not keep tools/list from answering. The log line
// also proves the runStdio call site ran with the client, not just the HTTP one.
func TestRunStdioWithDiscoveryFailureStillServesToolsList(t *testing.T) {
	cfg := config.Defaults()
	cfg.OpenSearch.DiscoverNodes = true

	var logBuf, out bytes.Buffer
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}` + "\n")

	err := Run(context.Background(), Deps{
		Config: cfg,
		Log:    logging.New(&logBuf, "debug", "text"),
		In:     in,
		Out:    &out,
		Client: unreachableClient(t),
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("stdout has %d lines; want exactly one JSON-RPC frame: %q", len(lines), out.String())
	}
	var frame struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      int             `json:"id"`
		Result  json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &frame); err != nil {
		t.Fatalf("stdout is not a JSON-RPC frame: %q: %v", lines[0], err)
	}
	var result struct {
		Tools *[]json.RawMessage `json:"tools"`
	}
	if err := json.Unmarshal(frame.Result, &result); err != nil || result.Tools == nil {
		t.Fatalf("frame is not a tools/list result: %s", lines[0])
	}
	if len(*result.Tools) != 1 {
		t.Errorf("tools/list returned %d tools; want 1 (ListIndexTool)", len(*result.Tools))
	}

	if !strings.Contains(logBuf.String(), "node discovery failed") {
		t.Errorf("log = %q; want the discovery failure", logBuf.String())
	}
}
