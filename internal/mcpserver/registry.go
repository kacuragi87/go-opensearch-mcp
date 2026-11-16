package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/kacuragi87/go-opensearch-mcp/internal/opensearch"
	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// ToolDeps is the subset of Deps a tool handler reads: the cluster client and
// the configured logger. It is a separate type from Deps so a handler cannot
// reach the transport's In/Out streams or the full config by accident, and so
// widening Deps never silently widens what a tool may touch. A field is added
// here when a handler is about to read it, the same rule Deps follows.
//
// Client may be nil: Deps.Client nil is a legal state (a test, or a startup
// that has not wired the cluster), so a handler must nil-check before use
// rather than assume the production wiring.
type ToolDeps struct {
	Client *opensearch.Client
	Log    *slog.Logger
}

// Tool describes one MCP tool as a static value: the exact MCP name, the
// description and input schema clients see from tools/list, and the handler
// that runs on tools/call.
//
// InputSchema is hand-written static JSON rather than a Go struct the library
// reflects over, because Python parity is a hard requirement pinned by a test:
// the hand-written document is what the test compares field by field, and it
// keeps the defaults and the absence of a required list under our control
// instead of the library's schema builder.
//
// Handler receives the arguments as json.RawMessage and parses them itself, so
// the tool owns its defaults and its error wording. It returns the text the
// client sees on success, or an error that RegisterTool maps to a tool-level
// isError result. It must never panic on bad arguments: mcp-go hands
// arguments to the handler without validating them against InputSchema unless
// WithInputSchemaValidation is set, and this server does not set it, so a
// malformed payload arrives as-is.
type Tool struct {
	Name        string
	Description string
	InputSchema json.RawMessage
	Handler     func(ctx context.Context, args json.RawMessage, deps ToolDeps) (string, error)
}

// RegisterTool adds tool to the mcp-go server, wiring its handler to the
// (string, error) signature tools are written in.
//
// mcp-go's AddTool silently overwrites a same-name tool (v1.5.0 stages into a
// map keyed by name). That is accepted: the tool list is a static literal in
// registerTools, a duplicate there is a mistake the maintainer sees in one
// file, and no runtime path adds tools.
func RegisterTool(s *mcpgo.MCPServer, deps ToolDeps, t Tool) {
	s.AddTool(mcp.NewToolWithRawSchema(t.Name, t.Description, t.InputSchema),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			raw, _ := req.GetRawArguments().(json.RawMessage)
			text, err := t.Handler(ctx, raw, deps)
			if err != nil {
				// A tool-originated failure is reported inside the result as
				// isError, not returned as a Go error: the model reads the text
				// in its context and can react, whereas a Go error becomes a
				// JSON-RPC protocol error with no content for it to learn from.
				return mcp.NewToolResultError(err.Error()), nil
			}
			return mcp.NewToolResultText(text), nil
		})
}

// registerTools adds every tool this build ships to the server. It is the
// single place the tool list is assembled, so adding a tool means adding it
// here and nowhere else.
//
// SEAM (policy slice): the category filter matrix lands in this loop. Until it
// does, every tool below is registered unconditionally — a tool is served if
// and only if it appears in the list, with no per-category enable/disable.
func registerTools(s *mcpgo.MCPServer, deps Deps) {
	toolDeps := ToolDeps{Client: deps.Client, Log: deps.Log}
	for _, t := range []Tool{
		listIndexTool(),
	} {
		RegisterTool(s, toolDeps, t)
	}
}

// listIndexTool is the first tool the server ships. Its name, description, and
// schema are already at Python parity because tools/list must show the real
// contract from the first tool that lands, even though the handler is still a
// placeholder.
//
// The schema carries only index and include_detail and no required list: the
// Go port deliberately omits the Python baseToolArgs per-call
// connection-override fields, so a client never sees parameters this build
// does not honor.
func listIndexTool() Tool {
	return Tool{
		Name:        listIndexToolName,
		Description: listIndexToolDescription,
		InputSchema: json.RawMessage(listIndexToolSchemaJSON),
		Handler:     listIndexToolHandler,
	}
}

const listIndexToolName = "ListIndexTool"

// listIndexToolDescription is the Python TOOL_REGISTRY entry's description,
// verbatim.
const listIndexToolDescription = "Lists indices in the OpenSearch cluster. If an index name or pattern is specified, return only information about the provided index or index pattern. The include_detail flag controls output: if False, returns only index name(s); if True (default), returns full metadata."

// listIndexToolSchemaJSON is the Python-parity input schema: the two fields
// from ListIndicesArgs with their verbatim descriptions and defaults, no
// required list.
const listIndexToolSchemaJSON = `{
  "type": "object",
  "properties": {
    "index": {
      "type": "string",
      "default": "",
      "description": "The name of the index or index pattern to get information for."
    },
    "include_detail": {
      "type": "boolean",
      "default": true,
      "description": "Whether to include detailed information. If False, returns only index name(s). If True, returns full metadata."
    }
  }
}`

// listIndexToolHandler is a placeholder: the tool is registered so tools/list
// shows its real contract, but its cluster logic lands in Task 3. It reports
// the call as a tool error rather than a success so a client never mistakes a
// missing implementation for an empty result, and it never reads args so a
// malformed payload cannot panic it.
func listIndexToolHandler(_ context.Context, _ json.RawMessage, _ ToolDeps) (string, error) {
	return "", fmt.Errorf("%s is not implemented yet", listIndexToolName)
}
