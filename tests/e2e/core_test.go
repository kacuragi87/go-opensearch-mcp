package e2e

import (
	"strings"

	core "github.com/kacuragi87/go-opensearch-mcp/internal/tools/core"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

// Core tools e2e tests.

// TestPPLQueryTool calls PPLQueryTool over the MCP wire. The vanilla
// OpenSearch testcontainer has no SQL/PPL plugin, so the endpoint is absent:
// like GetQueryInsightsTool, the error form is accepted when it names the
// status; a plugin-backed stand must answer with the results prefix.
func (s *E2ESuite) TestPPLQueryTool() {
	t := s.T()
	t.Helper()
	req := mcp.CallToolRequest{}
	req.Params.Name = core.ToolNamePPLQuery
	req.Params.Arguments = map[string]any{"query": "source=dev | head 5"}
	result, err := s.client.CallTool(s.ctx, req)
	s.Require().NoError(err, "PPLQueryTool: CallTool error")
	text := resultText(result)
	if !result.IsError {
		s.Require().True(len(text) > len("PPL query results:\n"),
			"PPLQueryTool: text = %q; want the results prefix plus a body", text)
		return
	}
	// The endpoint is absent on this stand: the error names the status.
	s.True(containsStatus(text), "PPLQueryTool: unexpected error: %s", text)
}

// TestGenericOpenSearchAPIGET calls GenericOpenSearchApiTool over the MCP
// wire against an endpoint every cluster answers: GET /_cluster/health.
func (s *E2ESuite) TestGenericOpenSearchAPIGET() {
	text := s.callTool(core.ToolNameGenericOpenSearchAPI, map[string]any{"path": "/_cluster/health"}, "OpenSearch API Response (GET /_cluster/health):\n")
	s.Contains(text, "cluster_name", "GenericOpenSearchApiTool: response must contain cluster_name")
}

// containsStatus reports whether an error text names an HTTP status (the
// error contract surfaces the status in the message).
func containsStatus(text string) bool {
	for _, code := range []string{"400", "401", "403", "404", "500", "502", "503"} {
		if strings.Contains(text, code) {
			return true
		}
	}
	return false
}
