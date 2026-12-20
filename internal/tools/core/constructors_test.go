package core

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// TestCoreConstructors checks the exported constructors the central
// registry (internal/tools) consumes: each returns its tool definition under
// the ToolName constant and a non-nil handler. Nothing is registered on a
// server here — registration is the registry's job. The nil client is only
// captured by the constructor, never called.
func TestCoreConstructors(t *testing.T) {
	cases := []struct {
		wantName string
		newTool  func() (mcp.Tool, mcpgo.ToolHandlerFunc)
	}{
		{ToolNamePPLQuery, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewPPLQuery(nil) }},
		{ToolNameGenericOpenSearchAPI, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewGenericOpenSearchAPI(nil, false, nil) }},
	}
	for _, tc := range cases {
		t.Run(tc.wantName, func(t *testing.T) {
			tool, handler := tc.newTool()
			if tool.Name != tc.wantName {
				t.Errorf("tool.Name = %q; want %q", tool.Name, tc.wantName)
			}
			if handler == nil {
				t.Error("handler = nil; want a ToolHandlerFunc")
			}
		})
	}
}

// callConstructor invokes a constructor's ToolHandlerFunc the way a tools/call
// does, mirroring the package's call helper: the raw envelope is preserved AND
// Arguments is unmarshalled from it, so the handler exercises the same decode
// path the wire drives. It fails on a Go error — a blocked write must answer
// with a tool error result, never a bare error (that would surface as
// JSON-RPC INTERNAL_ERROR and break the is_error metric contract).
func callConstructor(t *testing.T, handler mcpgo.ToolHandlerFunc, args map[string]any) (string, bool) {
	t.Helper()
	tcr := mcp.CallToolRequest{}
	if args != nil {
		raw, err := json.Marshal(args)
		if err != nil {
			t.Fatalf("marshal args: %v", err)
		}
		tcr.Params.RawArguments = raw
		if err := json.Unmarshal(raw, &tcr.Params.Arguments); err != nil {
			t.Fatalf("unmarshal args: %v", err)
		}
	}
	res, err := handler(context.Background(), tcr)
	if err != nil {
		t.Fatalf("handler returned a Go error; want an isError result: %v", err)
	}
	return textOf(t, res)
}

// requests returns the number of requests the fake cluster recorded.
func requests(fc *fakeCluster) int {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	return len(fc.seen)
}

func TestGenericOpenSearchAPIWriteBlocked(t *testing.T) {
	fc := startCluster(t, "", nil)
	var blocked []string
	_, handler := NewGenericOpenSearchAPI(fc.client(t), false, func(method string) {
		blocked = append(blocked, method)
	})
	text, isError := callConstructor(t, handler, map[string]any{
		"path":   "/dev/_doc",
		"method": "POST",
	})
	if !isError {
		t.Fatalf("text = %q; want a tool error", text)
	}
	if !strings.Contains(text, "write_blocked") {
		t.Errorf("text = %q; want the write_blocked message", text)
	}
	if len(blocked) != 1 || blocked[0] != "POST" {
		t.Errorf("onWriteBlocked = %v; want exactly [POST]", blocked)
	}
	if n := requests(fc); n != 0 {
		t.Errorf("cluster saw %d requests; want the write blocked before any request", n)
	}
}

func TestGenericOpenSearchAPIWriteAllowed(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/dev/_doc": `{"_index":"dev"}`,
	})
	_, handler := NewGenericOpenSearchAPI(fc.client(t), true, func(string) {
		t.Error("onWriteBlocked called with allowWrite=true")
	})
	text, isError := callConstructor(t, handler, map[string]any{
		"path":   "/dev/_doc",
		"method": "POST",
		"body":   map[string]any{"title": "x"},
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	if last := fc.lastRequest(t); last.Method != "POST" || last.Path != "/dev/_doc" {
		t.Errorf("request = %s %s; want POST /dev/_doc", last.Method, last.Path)
	}
}

// TestGenericOpenSearchAPIHeadNotBlocked pins that HEAD is not a write method:
// with allowWrite=false it passes the gate and runs.
func TestGenericOpenSearchAPIHeadNotBlocked(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/_cat/indices": `[{"index":"dev"}]`,
	})
	_, handler := NewGenericOpenSearchAPI(fc.client(t), false, func(string) {
		t.Error("onWriteBlocked called for HEAD")
	})
	_, isError := callConstructor(t, handler, map[string]any{
		"path":   "/_cat/indices",
		"method": "HEAD",
	})
	if isError {
		t.Fatal("HEAD blocked; want it to pass the gate")
	}
	if last := fc.lastRequest(t); last.Method != "HEAD" || last.Path != "/_cat/indices" {
		t.Errorf("request = %s %s; want HEAD /_cat/indices", last.Method, last.Path)
	}
}

// TestGenericOpenSearchAPIMissingMethod pins the tolerance for a missing
// method argument: the gate must not panic or block — the handler's own
// default (GET) applies, exactly as it does without the gate.
func TestGenericOpenSearchAPIMissingMethod(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/_cat/indices": `[{"index":"dev"}]`,
	})
	_, handler := NewGenericOpenSearchAPI(fc.client(t), false, func(string) {
		t.Error("onWriteBlocked called for the default method")
	})
	text, isError := callConstructor(t, handler, map[string]any{
		"path": "/_cat/indices",
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	if last := fc.lastRequest(t); last.Method != "GET" || last.Path != "/_cat/indices" {
		t.Errorf("request = %s %s; want the handler's default GET /_cat/indices", last.Method, last.Path)
	}
}
