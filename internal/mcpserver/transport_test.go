package mcpserver

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kacuragi87/go-opensearch-mcp/internal/logging"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools"
)

func TestHTTPTransportServesMCPAndHealth(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	// The default policy serves only core_tools (9); the full-catalog regex pins
	// all 47 tools — the 11 uncategorized indices/cluster reads belong to no
	// category, so only enabled_tools_regex reaches them (Python fixture parity).
	cfg := Config{
		Transport: "http",
		Host:      "127.0.0.1",
		Port:      portOf(t, addr),
		Tools:     tools.Config{AllowWrite: true, EnabledToolsRegex: []string{".*"}},
	}

	ctx, cancel := context.WithCancel(context.Background())
	// Registered before the goroutine starts: if any Fatal below fires, the test
	// must not leave Run serving for the rest of the binary's life.
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() { done <- New(cfg, logging.New(nil, "error", "text"), nil).Run(ctx) }()

	// A dedicated transport, not http.DefaultClient, so the connections this test
	// opens are the ones it can close. Both requests share it, which means the
	// POST reuses the keep-alive connection the readiness poll left behind.
	tr := &http.Transport{}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr}

	base := "http://" + addr
	// Poll readiness, not liveness: liveness answers 200 regardless of the ready
	// flag, so polling it would let this test pass even if serveHTTP never called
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
	//nolint:errcheck // test response body; close failure cannot affect the assertion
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
	if len(*tools.Result.Tools) != 47 {
		t.Errorf("tools/list returned %d tools; want 47 (full catalog via enabled_tools_regex)", len(*tools.Result.Tools))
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

// TestHTTPTransportServesMetricsEndToEnd pins the spec's end-to-end metrics
// contract: an initialize + tools/list over /mcp makes the counters appear at
// /metrics on the SAME port. A hooks-mounted-but-counter-never-visible bug
// would pass every unit-level assertion and fail only here.
func TestHTTPTransportServesMetricsEndToEnd(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	cfg := Config{Transport: "http", Host: "127.0.0.1", Port: portOf(t, addr)}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() { done <- New(cfg, logging.New(nil, "error", "text"), nil).Run(ctx) }()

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

	// initialize, then tools/list: both fire hooks the counters read.
	for _, body := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
	} {
		resp, err := client.Post(base+"/mcp", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("post: %v", err)
		}
		resp.Body.Close()
	}

	resp, err := client.Get(base + "/metrics")
	if err != nil {
		t.Fatalf("get /metrics: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /metrics status = %d; want 200", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read /metrics: %v", err)
	}
	text := string(body)
	for _, want := range []string{
		`mcp_opensearch_initialize_total{client_name="test",client_version="1.0"} 1`,
		"mcp_opensearch_list_tools_total 1",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("/metrics does not contain %q:\n%s", want, text)
		}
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
}

// TestHTTPTransportWriteBlockedCounterEndToEnd pins the write-block counter's
// whole chain: mcpserver.New builds the callback that counts into THIS
// server's metric set, tools.Register threads it to the GenericApi gate, the
// gate fires it on a blocked POST, and the counter appears at /metrics on the
// same listener. A callback built but never wired — or wired into a different
// server's set — passes every unit-level assertion and fails only here.
func TestHTTPTransportWriteBlockedCounterEndToEnd(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	// AllowWrite:false with core_tools enabled: GenericApi registers (it is a
	// read in the registry) and its runtime gate blocks POST. The nil client
	// is safe: the blocked path returns before the handler touches the
	// cluster.
	categories := []string{"core_tools"}
	cfg := Config{
		Transport: "http",
		Host:      "127.0.0.1",
		Port:      portOf(t, addr),
		Tools:     tools.Config{AllowWrite: false, EnabledCategories: &categories},
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() { done <- New(cfg, logging.New(nil, "error", "text"), nil).Run(ctx) }()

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

	// initialize, then the blocked call. The rejection must be a tool-level
	// error result (isError true), never a JSON-RPC error: that is the shape
	// the is_error metric contract depends on.
	initialize := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}`
	resp, err := client.Post(base+"/mcp", "application/json", strings.NewReader(initialize))
	if err != nil {
		t.Fatalf("post initialize: %v", err)
	}
	resp.Body.Close()

	call := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"GenericOpenSearchApiTool","arguments":{"path":"/x","method":"POST"}}}`
	callResp, err := client.Post(base+"/mcp", "application/json", strings.NewReader(call))
	if err != nil {
		t.Fatalf("post tools/call: %v", err)
	}
	var frame struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
	}
	if err := json.NewDecoder(callResp.Body).Decode(&frame); err != nil {
		t.Fatalf("decode tools/call response: %v", err)
	}
	defer callResp.Body.Close()
	if !frame.Result.IsError {
		t.Fatalf("blocked POST did not produce a tool error result: %+v", frame)
	}
	if len(frame.Result.Content) == 0 || !strings.Contains(frame.Result.Content[0].Text, "write_blocked") {
		t.Errorf("tool error text = %+v; want it to name write_blocked", frame.Result.Content)
	}

	// The counter must appear on the SAME listener, at count 1: one blocked
	// call is exactly one increment of the server's own metric set.
	resp, err = client.Get(base + "/metrics")
	if err != nil {
		t.Fatalf("get /metrics: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read /metrics: %v", err)
	}
	if !strings.Contains(string(body), `mcp_opensearch_write_blocked_total{method="POST"} 1`) {
		t.Errorf("/metrics does not contain the write-blocked counter:\n%s", body)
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
	//nolint:errcheck // test listener; close failure cannot affect the conflict assertion
	defer ln.Close()
	addr := ln.Addr().String()

	cfg := Config{Transport: "http", Host: "127.0.0.1", Port: portOf(t, addr)}

	err = New(cfg, logging.New(nil, "error", "text"), nil).Run(context.Background())
	if err == nil {
		t.Fatal("Run bound a port that was already in use; want an error")
	}
}

func TestUnknownTransportIsAnError(t *testing.T) {
	cfg := Config{Transport: "carrier-pigeon"}

	err := New(cfg, logging.New(nil, "error", "text"), nil).Run(context.Background())
	if err == nil {
		t.Fatal("expected error for unknown transport")
	}
}

// TestRunCancelledContextReturnsNil pins the shutdown contract: a cancelled
// context is how main.go asks the server to stop, and that is not a startup
// failure. Listen reports cancellation as an error; serveStdio must swallow it.
func TestRunCancelledContextReturnsNil(t *testing.T) {
	cfg := Config{Transport: "stdio"}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := New(cfg, logging.New(nil, "error", "text"), nil).Run(ctx); err != nil {
		t.Errorf("Run with a cancelled context = %v; want nil", err)
	}
}

// TestHTTPTransportRejectsNonLocalhostHost pins the default posture: the
// DNS-rebinding protection answers 403 when a loopback listener sees a
// non-loopback Host header — the reverse-proxy shape this package must keep.
func TestHTTPTransportRejectsNonLocalhostHost(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	cfg := Config{Transport: "http", Host: "127.0.0.1", Port: portOf(t, addr)}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() { done <- New(cfg, logging.New(nil, "error", "text"), nil).Run(ctx) }()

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

	// A loopback listener plus a non-loopback Host header is exactly what
	// mcp-go's rejectDNSRebinding answers with 403 — the reverse-proxy case.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/mcp",
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}`))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Host = "mcp.example.com"

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("post /mcp: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("POST /mcp with non-loopback Host status = %d; want 403", resp.StatusCode)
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
}

// TestHTTPTransportDisableLocalhostProtection flag lets the same request
// through: with the flag set the proxy-shaped request reaches the handler
// (200 on initialize) instead of being rejected.
func TestHTTPTransportDisableLocalhostProtection(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	cfg := Config{Transport: "http", Host: "127.0.0.1", Port: portOf(t, addr), DisableLocalhostProtection: true}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() { done <- New(cfg, logging.New(nil, "error", "text"), nil).Run(ctx) }()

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

	// Same proxy-shaped request as the default-posture test: with the flag on,
	// rejectDNSRebinding is skipped and the request reaches the handler.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/mcp",
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}`))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Host = "mcp.example.com"

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("post /mcp: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /mcp with non-loopback Host status = %d; want 200", resp.StatusCode)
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
