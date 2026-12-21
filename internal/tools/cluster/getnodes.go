package cluster

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameGetNodes = "GetNodesTool"

// toolGetNodes builds the tool definition. The schema mirrors the Python
// GetNodesArgs: node_id (string, optional), metric (string, optional).
func toolGetNodes() mcp.Tool {
	return mcp.NewTool(ToolNameGetNodes,
		mcp.WithDescription("Gets detailed information about nodes in the OpenSearch cluster, including static information like host system details, JVM info, processor type, node settings, thread pools, installed plugins, and more. Can be filtered by specific nodes and metrics."),
		mcp.WithString("node_id",
			mcp.Description("A comma-separated list of node IDs or names to limit the returned information. Supports node filters like _local, _master, master:true, data:false, etc. Defaults to _all."),
		),
		mcp.WithString("metric",
			mcp.Description("A comma-separated list of metric groups to include in the response. Options include: settings, os, process, jvm, thread_pool, transport, http, plugins, ingest, aggregations, indices. Defaults to all metrics."),
		),
	)
}

// toolGetNodesHandler ports Python's get_nodes_tool.
func toolGetNodesHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 1, Minor: 0, Patch: 0}); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	nodeID := tcr.GetString("node_id", "")
	metric := tcr.GetString("metric", "")

	body, err := c.NodesInfoRaw(ctx, nodeID, metric)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	// Raw bytes are the cluster's compact JSON (indices precedent).
	message := "Detailed node information"
	if nodeID != "" {
		message += " for nodes: " + nodeID
	} else {
		message += " for all nodes"
	}
	if metric != "" {
		message += " (metrics: " + metric + ")"
	}
	return mcp.NewToolResultText(message + ":\n" + string(body)), nil
}
