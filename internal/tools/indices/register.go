package indices

import (
	"context"

	"github.com/kacuragi87/go-opensearch-mcp/internal/client"
	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// Options carries the per-domain values the aggregator computed from the
// tool-visibility policy. The domain never reads the policy itself; the
// chain is tool → aggregator → cfg, and the aggregator hands each domain
// only what its tools need.
type Options struct {
	// MaxSizeLimit is the effective search-size cap for SearchIndexTool
	// (default 100; overridden via tools.Config.Overrides).
	MaxSizeLimit int
}

// Register wires the indices-domain tools into the server.
func Register(s *mcpgo.MCPServer, c *client.Client, opts Options) {
	s.AddTool(toolListIndex(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolListIndexHandler(ctx, c, tcr)
	})
	s.AddTool(toolIndexMapping(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolIndexMappingHandler(ctx, c, tcr)
	})
	s.AddTool(toolGetIndexInfo(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetIndexInfoHandler(ctx, c, tcr)
	})
	s.AddTool(toolGetIndexStats(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetIndexStatsHandler(ctx, c, tcr)
	})
	s.AddTool(toolGetShards(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetShardsHandler(ctx, c, tcr)
	})
	s.AddTool(toolGetSegments(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetSegmentsHandler(ctx, c, tcr)
	})
	s.AddTool(toolGetAllocation(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetAllocationHandler(ctx, c, tcr)
	})
	s.AddTool(toolSearchIndex(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolSearchIndexHandler(ctx, c, tcr, opts.MaxSizeLimit)
	})
}