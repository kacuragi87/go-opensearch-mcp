package indices

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// The NewXxx constructors expose each indices tool to the central registry
// (internal/tools), which builds ToolSpecs around them — the registry must not
// be imported from here (import cycle), so a constructor returns only
// (mcp.Tool, mcpgo.ToolHandlerFunc). Signatures are uniform — client plus the
// group config — so the registry table reads the same for every tool; only
// NewSearchIndex reads cfg (its size cap), the other handlers take no
// settings.

// NewListIndex builds the ListIndexTool definition and handler.
func NewListIndex(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolListIndex()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolListIndexHandler(ctx, c, tcr)
	}
}

// NewIndexMapping builds the IndexMappingTool definition and handler.
func NewIndexMapping(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolIndexMapping()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolIndexMappingHandler(ctx, c, tcr)
	}
}

// NewSearchIndex builds the SearchIndexTool definition and handler. The size
// cap comes from cfg.SearchIndex.MaxSizeLimit, defaulting to
// defaultMaxSizeLimit — the same resolution Register applies.
func NewSearchIndex(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	maxSizeLimit := defaultMaxSizeLimit
	if cfg.SearchIndex.MaxSizeLimit != nil {
		maxSizeLimit = *cfg.SearchIndex.MaxSizeLimit
	}
	tool := toolSearchIndex()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolSearchIndexHandler(ctx, c, tcr, maxSizeLimit)
	}
}

// NewGetShards builds the GetShardsTool definition and handler.
func NewGetShards(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolGetShards()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetShardsHandler(ctx, c, tcr)
	}
}

// NewGetIndexInfo builds the GetIndexInfoTool definition and handler.
func NewGetIndexInfo(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolGetIndexInfo()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetIndexInfoHandler(ctx, c, tcr)
	}
}

// NewGetIndexStats builds the GetIndexStatsTool definition and handler.
func NewGetIndexStats(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolGetIndexStats()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetIndexStatsHandler(ctx, c, tcr)
	}
}

// NewGetSegments builds the GetSegmentsTool definition and handler.
func NewGetSegments(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolGetSegments()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetSegmentsHandler(ctx, c, tcr)
	}
}

// NewGetAllocation builds the GetAllocationTool definition and handler.
func NewGetAllocation(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolGetAllocation()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetAllocationHandler(ctx, c, tcr)
	}
}

// NewCount builds the CountTool definition and handler. The group has no
// settings, so cfg is unused — the signature stays uniform for the registry.
func NewCount(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolCount()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolCountHandler(ctx, c, tcr)
	}
}

// NewExplain builds the ExplainTool definition and handler. cfg is unused, as
// in NewCount.
func NewExplain(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolExplain()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolExplainHandler(ctx, c, tcr)
	}
}

// NewMsearch builds the MsearchTool definition and handler. cfg is unused, as
// in NewCount.
func NewMsearch(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolMsearch()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolMsearchHandler(ctx, c, tcr)
	}
}
