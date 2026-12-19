// Package core is the core tool domain: it ports the Python tools that do not
// belong to indices, cluster or search — PPLQuery and the generic API
// passthrough. One file per tool; Register wires them into the server.
package core

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// Register wires the core-domain tools into the server. The group has no
// settings, so there is no cfg: every tool's parameters are call arguments.
func Register(s *mcpgo.MCPServer, c *client.Client) {
	s.AddTool(toolPPLQuery(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolPPLQueryHandler(ctx, c, tcr)
	})
	s.AddTool(toolGenericOpenSearchAPI(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGenericOpenSearchAPIHandler(ctx, c, tcr)
	})
}
