package cluster

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const toolNameGetNodesHotThreads = "GetNodesHotThreadsTool"

// toolGetNodesHotThreads builds the tool definition. The Python
// GetNodesHotThreadsArgs has no parameters.
func toolGetNodesHotThreads() mcp.Tool {
	return mcp.NewTool(toolNameGetNodesHotThreads,
		mcp.WithDescription("Gets information about hot threads in the cluster nodes from the /_nodes/hot_threads endpoint."),
	)
}

// toolGetNodesHotThreadsHandler ports Python's get_nodes_hot_threads_tool. The
// hot_threads API returns text, not JSON, so the body is emitted verbatim —
// Python does not format it, and neither does this.
func toolGetNodesHotThreadsHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 1, Minor: 0, Patch: 0}); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	body, err := c.HotThreadsRaw(ctx)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	return mcp.NewToolResultText("Hot threads information from /_nodes/hot_threads endpoint:\n" + string(body)), nil
}
