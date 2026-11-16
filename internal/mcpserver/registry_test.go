package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/kacuragi87/go-opensearch-mcp/internal/config"
	"github.com/kacuragi87/go-opensearch-mcp/internal/logging"
)

// wantListIndexToolDescription is the Python TOOL_REGISTRY ListIndexTool
// description, verbatim. It is hardcoded here rather than read from registry.go
// so this test is an independent check: if the shipped description drifts from
// the Python baseline, the served value no longer matches this constant and the
// test fails. Keep it in sync with
// refs/opensearch-mcp-server-py/src/tools/tools.py (TOOL_REGISTRY).
const wantListIndexToolDescription = "Lists indices in the OpenSearch cluster. If an index name or pattern is specified, return only information about the provided index or index pattern. The include_detail flag controls output: if False, returns only index name(s); if True (default), returns full metadata."

// driveStdio runs a stdio session: each request goes on its own line, and the
// returned slice holds the response frames, one per line. It mirrors how a real
// MCP client talks to the server over stdio and stays hermetic — no client is
// wired, so discovery is a no-op and nothing touches the network.
func driveStdio(t *testing.T, requests ...string) []string {
	t.Helper()
	var in strings.Builder
	for _, r := range requests {
		in.WriteString(r)
		in.WriteByte('\n')
	}
	var out, logBuf bytes.Buffer
	err := Run(context.Background(), Deps{
		Config: config.Defaults(),
		Log:    logging.New(&logBuf, "debug", "text"),
		In:     strings.NewReader(in.String()),
		Out:    &out,
	})
	if err != nil {
		t.Fatalf("Run: %v\nlog:\n%s", err, logBuf.String())
	}
	text := out.String()
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// frame is the common shape of a JSON-RPC response: either a result or an
// error, never both.
type frame struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Result json.RawMessage `json:"result"`
}

// TestToolsListServesListIndexTool pins the slice's headline contract: tools/list
// over a driven stdio session names exactly one tool, ListIndexTool, with the
// Python-parity description and schema.
func TestToolsListServesListIndexTool(t *testing.T) {
	frames := driveStdio(t, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if len(frames) != 1 {
		t.Fatalf("tools/list produced %d frames; want exactly 1: %s", len(frames), strings.Join(frames, "\n"))
	}
	var f frame
	if err := json.Unmarshal([]byte(frames[0]), &f); err != nil {
		t.Fatalf("frame is not JSON: %v: %s", err, frames[0])
	}
	if f.Error != nil {
		t.Fatalf("tools/list returned a JSON-RPC error (code %d %q); want a result", f.Error.Code, f.Error.Message)
	}
	var result struct {
		Tools []struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			InputSchema json.RawMessage `json:"inputSchema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(f.Result, &result); err != nil {
		t.Fatalf("result is not a tools/list result: %v: %s", err, f.Result)
	}
	if len(result.Tools) != 1 {
		t.Fatalf("tools/list returned %d tools; want exactly 1 (ListIndexTool): %s", len(result.Tools), f.Result)
	}
	tool := result.Tools[0]
	if tool.Name != "ListIndexTool" {
		t.Errorf("tool name = %q; want ListIndexTool", tool.Name)
	}
	if tool.Description != wantListIndexToolDescription {
		t.Errorf("tool description = %q; want the verbatim Python description %q", tool.Description, wantListIndexToolDescription)
	}
	checkListIndexSchema(t, tool.InputSchema)
}

// TestToolsCallMalformedArgumentsIsAToolError pins the malformed-arguments
// contract: a tools/call whose arguments are a valid JSON value but not an
// object must come back as a tool-level isError result, not a panic and not an
// empty success. mcp-go does not validate arguments against the schema
// (WithInputSchemaValidation is not set), so the payload reaches the handler;
// the handler answers with an error and never reads the payload.
func TestToolsCallMalformedArgumentsIsAToolError(t *testing.T) {
	frames := driveStdio(t, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"ListIndexTool","arguments":"not-an-object"}}`)
	if len(frames) != 1 {
		t.Fatalf("tools/call produced %d frames; want exactly 1: %s", len(frames), strings.Join(frames, "\n"))
	}
	var f frame
	if err := json.Unmarshal([]byte(frames[0]), &f); err != nil {
		t.Fatalf("frame is not JSON: %v: %s", err, frames[0])
	}
	if f.Error != nil {
		t.Fatalf("tools/call returned a JSON-RPC error (code %d %q); want a tool-level isError result", f.Error.Code, f.Error.Message)
	}
	var result struct {
		IsError bool `json:"isError"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(f.Result, &result); err != nil {
		t.Fatalf("result is not a tools/call result: %v: %s", err, f.Result)
	}
	if !result.IsError {
		t.Error("isError = false; want true for malformed arguments")
	}
	if len(result.Content) == 0 || result.Content[0].Text == "" {
		t.Errorf("result content = %+v; want a non-empty error message, not an empty success", result.Content)
	}
}

// TestListIndexToolSchemaParity pins the schema against the Python baseline
// directly, without a session: the contract is about the schema value, and a
// session would only add transport noise to a pure data assertion.
func TestListIndexToolSchemaParity(t *testing.T) {
	checkListIndexSchema(t, listIndexTool().InputSchema)
}

// checkListIndexSchema asserts the input schema matches the Python baseline:
// exactly the index and include_detail properties, each with its type, default,
// and verbatim description, and no required list. The expected values are
// hardcoded here (from refs/opensearch-mcp-server-py/src/tools/tool_params.py's
// ListIndicesArgs) so the test fails if the shipped schema drifts.
func checkListIndexSchema(t *testing.T, schema json.RawMessage) {
	t.Helper()
	var s struct {
		Type       string   `json:"type"`
		Required   []string `json:"required"`
		Properties map[string]struct {
			Type        string `json:"type"`
			Default     any    `json:"default"`
			Description string `json:"description"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(schema, &s); err != nil {
		t.Fatalf("inputSchema is not a JSON object: %v: %s", err, schema)
	}
	if s.Type != "object" {
		t.Errorf("schema.type = %q; want object", s.Type)
	}
	if s.Required != nil {
		t.Errorf("schema.required = %v; want absent (neither field is required)", s.Required)
	}
	if len(s.Properties) != 2 {
		t.Fatalf("schema has %d properties; want exactly index and include_detail: %s", len(s.Properties), schema)
	}
	idx, ok := s.Properties["index"]
	if !ok {
		t.Fatalf("schema has no index property: %s", schema)
	}
	if idx.Type != "string" {
		t.Errorf("index.type = %q; want string", idx.Type)
	}
	if idx.Default != "" {
		t.Errorf("index.default = %#v; want the empty string", idx.Default)
	}
	if idx.Description != "The name of the index or index pattern to get information for." {
		t.Errorf("index.description = %q; want the verbatim Python description", idx.Description)
	}
	inc, ok := s.Properties["include_detail"]
	if !ok {
		t.Fatalf("schema has no include_detail property: %s", schema)
	}
	if inc.Type != "boolean" {
		t.Errorf("include_detail.type = %q; want boolean", inc.Type)
	}
	if inc.Default != true {
		t.Errorf("include_detail.default = %#v; want true", inc.Default)
	}
	if inc.Description != "Whether to include detailed information. If False, returns only index name(s). If True, returns full metadata." {
		t.Errorf("include_detail.description = %q; want the verbatim Python description", inc.Description)
	}
}
