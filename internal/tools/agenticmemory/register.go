// Package agenticmemory is the agentic-memory tool domain: the port of the
// Python agentic-memory tools that let agents create memory sessions, add,
// get, update, delete and search memories. One file per tool; Register wires
// them into the server.
package agenticmemory

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// Register wires the agentic-memory-domain tools into the server. cfg is the
// group's typed configuration, mapped from TOML by the aggregator.
func Register(s *mcpgo.MCPServer, c *client.Client, cfg Config) {
	s.AddTool(toolCreateAgenticMemorySession(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolCreateAgenticMemorySessionHandler(ctx, c, cfg, tcr)
	})
	s.AddTool(toolAddAgenticMemories(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolAddAgenticMemoriesHandler(ctx, c, cfg, tcr)
	})
	s.AddTool(toolGetAgenticMemory(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetAgenticMemoryHandler(ctx, c, cfg, tcr)
	})
	s.AddTool(toolUpdateAgenticMemory(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolUpdateAgenticMemoryHandler(ctx, c, cfg, tcr)
	})
	s.AddTool(toolDeleteAgenticMemoryByID(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolDeleteAgenticMemoryByIDHandler(ctx, c, cfg, tcr)
	})
	s.AddTool(toolDeleteAgenticMemoryByQuery(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolDeleteAgenticMemoryByQueryHandler(ctx, c, cfg, tcr)
	})
	s.AddTool(toolSearchAgenticMemory(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolSearchAgenticMemoryHandler(ctx, c, cfg, tcr)
	})
}
