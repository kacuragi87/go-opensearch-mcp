package e2e

import (
	"strings"

	cluster "github.com/kacuragi87/go-opensearch-mcp/internal/tools/cluster"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

// Cluster tools e2e tests.

func (s *E2ESuite) TestListClustersTool() {
	text := s.callTool(cluster.ToolNameListClusters, map[string]any{}, "Available clusters:\n")
	list := strings.TrimPrefix(text, "Available clusters:\n")
	s.True(strings.HasPrefix(list, "[") && list != "[]", "ListClustersTool: cluster names must be a non-empty JSON array, got %q", list)
}

func (s *E2ESuite) TestGetClusterStateTool() {
	text := s.callTool(cluster.ToolNameGetClusterState, map[string]any{}, "Cluster state information:\n")
	s.Contains(text, "cluster_name", "GetClusterStateTool: response must contain cluster_name")
}

func (s *E2ESuite) TestCatNodesTool() {
	text := s.callTool(cluster.ToolNameCatNodes, map[string]any{}, "Node information for the cluster:\n")
	s.Contains(text, " | ", "CatNodesTool: response must contain a pipe-delimited table")
}

func (s *E2ESuite) TestGetNodesTool() {
	s.callTool(cluster.ToolNameGetNodes, map[string]any{}, "Detailed node information for all nodes:\n")
}

func (s *E2ESuite) TestGetNodesHotThreadsTool() {
	text := s.callTool(cluster.ToolNameGetNodesHotThreads, map[string]any{}, "Hot threads information from /_nodes/hot_threads endpoint:\n")
	s.Contains(text, "Hot threads", "GetNodesHotThreadsTool: response must contain the hot threads text")
}

func (s *E2ESuite) TestGetLongRunningTasksTool() {
	t := s.T()
	t.Helper()
	req := mcp.CallToolRequest{}
	req.Params.Name = cluster.ToolNameGetLongRunningTasks
	req.Params.Arguments = map[string]any{}
	result, err := s.client.CallTool(s.ctx, req)
	s.Require().NoError(err, "GetLongRunningTasksTool: CallTool error")
	s.Require().False(result.IsError, "GetLongRunningTasksTool: tool error: %s", resultText(result))
	text := resultText(result)
	s.True(text == "No tasks found in the cluster." || strings.HasPrefix(text, "Top "),
		"GetLongRunningTasksTool: text = %q; want the no-tasks message or the Top prefix", text)
}

func (s *E2ESuite) TestGetQueryInsightsTool() {
	t := s.T()
	t.Helper()
	req := mcp.CallToolRequest{}
	req.Params.Name = cluster.ToolNameGetQueryInsights
	req.Params.Arguments = map[string]any{}
	result, err := s.client.CallTool(s.ctx, req)
	s.Require().NoError(err, "GetQueryInsightsTool: CallTool error")
	text := resultText(result)
	if !result.IsError {
		s.Require().True(strings.HasPrefix(text, "Query insights from /_insights/top_queries endpoint:\n"),
			"GetQueryInsightsTool: text = %q; want the query-insights prefix", text)
		return
	}
	// The endpoint is absent on this stand: the error names the status.
	s.Contains(text, "404", "GetQueryInsightsTool: unexpected error: %s", text)
}
