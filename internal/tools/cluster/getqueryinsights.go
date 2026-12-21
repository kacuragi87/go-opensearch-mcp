package cluster

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameGetQueryInsights = "GetQueryInsightsTool"

// toolGetQueryInsights builds the tool definition. The Python
// GetQueryInsightsArgs has no parameters.
func toolGetQueryInsights() mcp.Tool {
	return mcp.NewTool(ToolNameGetQueryInsights,
		mcp.WithDescription("Gets query insights from the /_insights/top_queries endpoint, showing information about query patterns and performance."),
	)
}

// toolGetQueryInsightsHandler ports Python's get_query_insights_tool. The
// endpoint requires OpenSearch 2.12+ (Python's TOOL_REGISTRY min_version).
func toolGetQueryInsightsHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 2, Minor: 12, Patch: 0}); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	body, err := c.QueryInsightsRaw(ctx)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	// Raw bytes are the cluster's compact JSON (indices precedent).
	return mcp.NewToolResultText("Query insights from /_insights/top_queries endpoint:\n" + string(body)), nil
}
