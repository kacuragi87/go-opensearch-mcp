package cluster

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameClusterHealth = "ClusterHealthTool"

// toolClusterHealth builds the tool definition. The schema mirrors the Python
// generated ClusterHealthTool: a single optional index parameter (the spec's
// query parameters are $ref entries the generator drops, so none are exposed).
func toolClusterHealth() mcp.Tool {
	return mcp.NewTool(ToolNameClusterHealth,
		mcp.WithDescription("Returns basic information about the health of the cluster."),
		mcp.WithString("index",
			mcp.Description("Limit the health information to the specified indices"),
		),
	)
}

// toolClusterHealthHandler ports the Python generated cluster.health tool. The
// response is returned bare — no message prefix — because Python's
// tool_generator returns json.dumps(response) with no prefix and this port
// mirrors that (spec §Response and errors). This is a deliberate divergence
// from the prefixed house style of the hand-written cluster tools.
func toolClusterHealthHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 1, Minor: 0, Patch: 0}); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	index := tcr.GetString("index", "")
	body, err := c.ClusterHealthRaw(ctx, index)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	return mcp.NewToolResultText(string(body)), nil
}
