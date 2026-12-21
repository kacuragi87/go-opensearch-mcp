package cluster

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameGetClusterState = "GetClusterStateTool"

// toolGetClusterState builds the tool definition. The schema mirrors the
// Python GetClusterStateArgs: metric (string, optional), index (string,
// optional).
func toolGetClusterState() mcp.Tool {
	return mcp.NewTool(ToolNameGetClusterState,
		mcp.WithDescription("Gets the current state of the cluster including node information, index settings, and more. Can be filtered by specific metrics and indices."),
		mcp.WithString("metric",
			mcp.Description("Limit the information returned to the specified metrics. Options include: _all, blocks, metadata, nodes, routing_table, routing_nodes, master_node, version"),
		),
		mcp.WithString("index",
			mcp.Description("Limit the information returned to the specified indices"),
		),
	)
}

// toolGetClusterStateHandler ports Python's get_cluster_state_tool.
func toolGetClusterStateHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 1, Minor: 0, Patch: 0}); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	metric := tcr.GetString("metric", "")
	index := tcr.GetString("index", "")

	body, err := c.ClusterStateRaw(ctx, metric, index)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	// Raw bytes are the cluster's compact JSON (indices precedent).
	message := "Cluster state information"
	if metric != "" {
		message += " for metric: " + metric
	}
	if index != "" {
		message += ", filtered by index: " + index
	}
	return mcp.NewToolResultText(message + ":\n" + string(body)), nil
}
