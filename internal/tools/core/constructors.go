package core

import (
	"context"
	"strings"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// The NewXxx constructors expose each core tool to the central registry
// (internal/tools), which builds ToolSpecs around them — the registry must not
// be imported from here (import cycle), so a constructor returns only
// (mcp.Tool, mcpgo.ToolHandlerFunc). The group has no settings, so the plain
// wrap takes only the client; NewGenericOpenSearchAPI adds the runtime write
// gate: the Python tool registers with every method but blocks writes at
// runtime when allow_write is false, so the gate lives in the handler, not in
// registry metadata.

// NewPPLQuery builds the PPLQueryTool definition and handler. POST is this
// tool's only method, but Python marks it bypass_write_filter — the exemption
// is registry metadata, so this constructor is a plain wrap.
func NewPPLQuery(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolPPLQuery()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolPPLQueryHandler(ctx, c, tcr)
	}
}

// NewGenericOpenSearchAPI builds the GenericOpenSearchApiTool definition and
// handler with the runtime write gate. When allowWrite is false, an explicit
// POST/PUT/DELETE/PATCH method is rejected with a tool error result — never a
// bare Go error, which would surface as JSON-RPC INTERNAL_ERROR and break the
// is_error metric contract — and onWriteBlocked is invoked for the rejection
// metric. HEAD and GET pass through; a missing or non-string method falls back
// to the handler's own default (GET) via GetString, so the gate only ever
// fires on an explicit write-method string.
func NewGenericOpenSearchAPI(c *client.Client, allowWrite bool, onWriteBlocked func(string)) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolGenericOpenSearchAPI()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if !allowWrite {
			if method := strings.ToUpper(tcr.GetString("method", "GET")); method == "POST" || method == "PUT" || method == "DELETE" || method == "PATCH" {
				if onWriteBlocked != nil {
					onWriteBlocked(method)
				}
				return mcp.NewToolResultError(client.WriteBlocked(method).Error()), nil
			}
		}
		return toolGenericOpenSearchAPIHandler(ctx, c, tcr)
	}
}
