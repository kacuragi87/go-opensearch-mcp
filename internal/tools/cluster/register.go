// Package cluster is the cluster/nodes tool domain: it ports the Python
// group of the same name (ListClusters, GetClusterState, CatNodes, GetNodes,
// GetNodesHotThreads, GetLongRunningTasks, GetQueryInsights). One file per
// tool; Register wires them into the server.
package cluster

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// Register wires the cluster/nodes-domain tools into the server. The group has
// no settings, so there is no cfg: every tool's parameters are call arguments.
func Register(s *mcpgo.MCPServer, c *client.Client) {
	s.AddTool(toolListClusters(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolListClustersHandler(ctx, c, tcr)
	})
	s.AddTool(toolGetClusterState(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetClusterStateHandler(ctx, c, tcr)
	})
	s.AddTool(toolGetNodes(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetNodesHandler(ctx, c, tcr)
	})
	s.AddTool(toolCatNodes(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolCatNodesHandler(ctx, c, tcr)
	})
	s.AddTool(toolGetLongRunningTasks(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetLongRunningTasksHandler(ctx, c, tcr)
	})
	s.AddTool(toolGetNodesHotThreads(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetNodesHotThreadsHandler(ctx, c, tcr)
	})
	s.AddTool(toolGetQueryInsights(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetQueryInsightsHandler(ctx, c, tcr)
	})
}
