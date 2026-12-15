package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	indices "github.com/kacuragi87/go-opensearch-mcp/internal/tools/indices"

	"github.com/kacuragi87/go-opensearch-mcp/internal/logging"
	"github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

func decodeLine(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &m); err != nil {
		t.Fatalf("output is not JSON: %v (%q)", err, buf.String())
	}
	return m
}

// fireBeforeCallTool runs every before-call-tool hook the way mcp-go does.
func fireBeforeCallTool(t *testing.T, h *mcpgo.Hooks, id any, req *mcp.CallToolRequest) {
	t.Helper()
	for _, hook := range h.OnBeforeCallTool {
		hook(context.Background(), id, req)
	}
}

// fireAfterCallTool runs every after-call-tool hook the way mcp-go does, so
// the test does not depend on which index the log hook landed at.
func fireAfterCallTool(t *testing.T, h *mcpgo.Hooks, id any, req *mcp.CallToolRequest, result any) {
	t.Helper()
	for _, hook := range h.OnAfterCallTool {
		hook(context.Background(), id, req, result)
	}
}

// TestToolCallLogHookRecordsSuccess pins the log record for a successful call:
// event_type tool_call, the tool name, a duration_ms, and no error field.
func TestToolCallLogHookRecordsSuccess(t *testing.T) {
	var buf bytes.Buffer
	hooks := Hooks(logging.New(&buf, "info", "json"))

	req := &mcp.CallToolRequest{}
	req.Params.Name = indices.ToolNameListIndex
	fireBeforeCallTool(t, hooks, "id1", req)
	fireAfterCallTool(t, hooks, "id1", req, &mcp.CallToolResult{Content: []mcp.Content{
		mcp.TextContent{Type: mcp.ContentTypeText, Text: "ok"},
	}})

	rec := decodeLine(t, &buf)
	if rec["event_type"] != "tool_call" {
		t.Errorf("event_type = %v", rec["event_type"])
	}
	if rec["tool"] != indices.ToolNameListIndex {
		t.Errorf("tool = %v", rec["tool"])
	}
	if _, present := rec["error"]; present {
		t.Errorf("error must be absent on success: %v", rec)
	}
	if _, ok := rec["duration_ms"].(float64); !ok {
		t.Errorf("duration_ms missing: %v", rec)
	}
}

// TestToolCallLogHookRecordsErrorText pins the log record for an IsError
// result: the error field carries the tool's own message, not a generic one.
func TestToolCallLogHookRecordsErrorText(t *testing.T) {
	var buf bytes.Buffer
	hooks := Hooks(logging.New(&buf, "info", "json"))

	req := &mcp.CallToolRequest{}
	req.Params.Name = indices.ToolNameListIndex
	fireBeforeCallTool(t, hooks, "id2", req)
	fireAfterCallTool(t, hooks, "id2", req, mcp.NewToolResultError("cluster unreachable"))

	rec := decodeLine(t, &buf)
	if rec["event_type"] != "tool_call" {
		t.Errorf("event_type = %v", rec["event_type"])
	}
	if rec["error"] != "cluster unreachable" {
		t.Errorf("error = %v; want the tool's message", rec["error"])
	}
}

// TestToolCallLogHookOnErrorDropsStart pins the leak guard: a tools/call that
// fails before the handler (tool not found) fires onError, not the after-hook;
// the start entry must be dropped so a later call with the same id still works.
func TestToolCallLogHookOnErrorDropsStart(t *testing.T) {
	var buf bytes.Buffer
	hooks := Hooks(logging.New(&buf, "info", "json"))

	req := &mcp.CallToolRequest{}
	req.Params.Name = indices.ToolNameListIndex
	fireBeforeCallTool(t, hooks, "id3", req)
	hooks.OnError[0](context.Background(), "id3", mcp.MethodToolsCall, req, errTest)

	// No after-hook fired, so no record; the entry is gone. A second call with
	// the same id still works, proving the map is not polluted.
	fireBeforeCallTool(t, hooks, "id3", req)
	fireAfterCallTool(t, hooks, "id3", req, &mcp.CallToolResult{})

	rec := decodeLine(t, &buf)
	if rec["event_type"] != "tool_call" {
		t.Errorf("event_type = %v", rec["event_type"])
	}
}

var errTest = &testErr{}

type testErr struct{}

func (*testErr) Error() string { return "boom" }
