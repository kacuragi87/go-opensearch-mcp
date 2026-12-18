package cluster

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameListClusters = "ListClustersTool"

// toolListClusters builds the tool definition. The Python ListClustersArgs has
// no parameters.
func toolListClusters() mcp.Tool {
	return mcp.NewTool(ToolNameListClusters,
		mcp.WithDescription("Lists all available OpenSearch clusters configured in the server. Returns the cluster names that can be used with other tools."),
	)
}

// toolListClustersHandler ports Python's list_clusters_tool with the spec's
// option-(a) ruling: Python lists a YAML cluster registry with no backend
// call; the Go server has one cluster, so the connected cluster's name is the
// answer. Unlike Python's registry listing this can fail on an unreachable
// cluster — the error names the connection problem (accepted deviation).
func toolListClustersHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	name, err := c.ClusterName(ctx)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	namesJSON, err := format.FormatJSON([]string{name})
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	return mcp.NewToolResultText("Available clusters:\n" + namesJSON), nil
}
