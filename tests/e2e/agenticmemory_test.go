package e2e

import (
	"strings"

	agenticmemory "github.com/kacuragi87/go-opensearch-mcp/internal/tools/agenticmemory"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

// Agentic memory tools e2e tests. The vanilla OpenSearch testcontainer has no
// ML Commons plugin, so the memory endpoints are absent: like the PPL and
// query-insights tools, the error form is accepted when it names the status; a
// plugin-backed stand must answer with the tool's results prefix.

// TestCreateAgenticMemorySessionTool calls CreateAgenticMemorySessionTool
// over the MCP wire.
func (s *E2ESuite) TestCreateAgenticMemorySessionTool() {
	t := s.T()
	t.Helper()
	req := mcp.CallToolRequest{}
	req.Params.Name = agenticmemory.ToolNameCreateAgenticMemorySession
	req.Params.Arguments = map[string]any{"memory_container_id": "e2e-container"}
	result, err := s.client.CallTool(s.ctx, req)
	s.Require().NoError(err, "CreateAgenticMemorySessionTool: CallTool error")
	text := resultText(result)
	if !result.IsError {
		s.Require().True(strings.HasPrefix(text, "Session created:\n"),
			"CreateAgenticMemorySessionTool: text = %q; want the Session created prefix", text)
		return
	}
	// The endpoint is absent on this stand: the error names the status.
	s.True(containsStatus(text), "CreateAgenticMemorySessionTool: unexpected error: %s", text)
}

// TestSearchAgenticMemoryTool calls SearchAgenticMemoryTool over the MCP wire.
func (s *E2ESuite) TestSearchAgenticMemoryTool() {
	t := s.T()
	t.Helper()
	req := mcp.CallToolRequest{}
	req.Params.Name = agenticmemory.ToolNameSearchAgenticMemory
	req.Params.Arguments = map[string]any{
		"memory_container_id": "e2e-container",
		"type":                "working",
		"query":               map[string]any{"match_all": map[string]any{}},
	}
	result, err := s.client.CallTool(s.ctx, req)
	s.Require().NoError(err, "SearchAgenticMemoryTool: CallTool error")
	text := resultText(result)
	if !result.IsError {
		s.Require().True(strings.HasPrefix(text, "Search results (working):\n"),
			"SearchAgenticMemoryTool: text = %q; want the Search results (working) prefix", text)
		return
	}
	// The endpoint is absent on this stand: the error names the status.
	s.True(containsStatus(text), "SearchAgenticMemoryTool: unexpected error: %s", text)
}
