package cluster

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// The NewXxx constructors expose each cluster tool to the central registry
// (internal/tools), which builds ToolSpecs around them — the registry must not
// be imported from here (import cycle), so a constructor returns only
// (mcp.Tool, mcpgo.ToolHandlerFunc). The group has no settings, so every
// constructor takes only the client.

// NewGetClusterState builds the GetClusterStateTool definition and handler.
func NewGetClusterState(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolGetClusterState()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetClusterStateHandler(ctx, c, tcr)
	}
}

// NewGetNodes builds the GetNodesTool definition and handler.
func NewGetNodes(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolGetNodes()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetNodesHandler(ctx, c, tcr)
	}
}

// NewCatNodes builds the CatNodesTool definition and handler.
func NewCatNodes(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolCatNodes()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolCatNodesHandler(ctx, c, tcr)
	}
}

// NewGetNodesHotThreads builds the GetNodesHotThreadsTool definition and handler.
func NewGetNodesHotThreads(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolGetNodesHotThreads()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetNodesHotThreadsHandler(ctx, c, tcr)
	}
}

// NewGetLongRunningTasks builds the GetLongRunningTasksTool definition and handler.
func NewGetLongRunningTasks(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolGetLongRunningTasks()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetLongRunningTasksHandler(ctx, c, tcr)
	}
}

// NewGetQueryInsights builds the GetQueryInsightsTool definition and handler.
func NewGetQueryInsights(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolGetQueryInsights()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetQueryInsightsHandler(ctx, c, tcr)
	}
}

// NewListClusters builds the ListClustersTool definition and handler.
func NewListClusters(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolListClusters()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolListClustersHandler(ctx, c, tcr)
	}
}

// NewClusterHealth builds the ClusterHealthTool definition and handler.
func NewClusterHealth(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolClusterHealth()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolClusterHealthHandler(ctx, c, tcr)
	}
}
