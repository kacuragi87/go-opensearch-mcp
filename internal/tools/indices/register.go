package indices

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// defaultMaxSizeLimit is the search-size cap when the config leaves it unset.
const defaultMaxSizeLimit = 100

// Register wires the indices-domain tools into the server. cfg is the group's
// typed configuration, mapped from TOML by the aggregator.
func Register(s *mcpgo.MCPServer, c *client.Client, cfg Config) {
	maxSizeLimit := defaultMaxSizeLimit
	if cfg.SearchIndex.MaxSizeLimit != nil {
		maxSizeLimit = *cfg.SearchIndex.MaxSizeLimit
	}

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
		return toolSearchIndexHandler(ctx, c, tcr, maxSizeLimit)
	})
}
