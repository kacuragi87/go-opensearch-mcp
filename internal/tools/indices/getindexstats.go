package indices

import (
	"context"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameGetIndexStats = "GetIndexStatsTool"

// toolGetIndexStats builds the tool definition. The schema mirrors the Python
// GetIndexStatsArgs: index (string, required), metric (string, optional).
func toolGetIndexStats() mcp.Tool {
	return mcp.NewTool(ToolNameGetIndexStats,
		mcp.WithDescription("Gets statistics about an index including document count, store size, indexing and search performance metrics. Can be filtered to specific metrics."),
		mcp.WithString("index",
			mcp.Description("The name of the index to get statistics for. Wildcards are supported."),
			mcp.Required(),
		),
		mcp.WithString("metric",
			mcp.Description("Limit the information returned to the specified metrics. Options include: _all, completion, docs, fielddata, flush, get, indexing, merge, query_cache, refresh, request_cache, search, segments, store, warmer, bulk"),
		),
	)
}

// toolGetIndexStatsHandler ports the Python get_index_stats_tool.
func toolGetIndexStatsHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 1, Minor: 0, Patch: 0}); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	index, idxErr := requireIndex(tcr)
	if idxErr != nil {
		return idxErr, nil
	}
	metric := tcr.GetString("metric", "")

	body, err := c.IndexStatsRaw(ctx, index, metric)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	// Raw bytes are the cluster's compact JSON (see IndexMappingRaw).
	message := "Statistics for index: " + index
	if metric != "" {
		message += " (metrics: " + metric + ")"
	}
	return mcp.NewToolResultText(message + ":\n" + string(body)), nil
}
