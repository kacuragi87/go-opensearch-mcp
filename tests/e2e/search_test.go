package e2e

import (
	"context"
	"encoding/json"
	"strings"

	search "github.com/kacuragi87/go-opensearch-mcp/internal/tools/search"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

// TestSearchQuerySetsE2E calls SearchQuerySetsTool over the MCP wire.
func (s *E2ESuite) TestSearchQuerySetsE2E() {
	ctx, cancel := context.WithTimeout(s.ctx, 30*1e9) // 30s
	defer cancel()

	req := mcp.CallToolRequest{}
	req.Params.Name = search.ToolNameSearchQuerySets
	res, err := s.client.CallTool(ctx, req)
	s.Require().NoError(err, "CallTool: %v", err)
	s.Require().False(res.IsError, "tool error: %v", res.Content)

	text := res.Content[0].(mcp.TextContent).Text
	s.Require().True(strings.HasPrefix(text, "Query set search results:\n"), "text = %q; want the Query set search results prefix", text)
}

// TestSearchSearchConfigurationsE2E calls SearchSearchConfigurationsTool over the MCP wire.
func (s *E2ESuite) TestSearchSearchConfigurationsE2E() {
	ctx, cancel := context.WithTimeout(s.ctx, 30*1e9)
	defer cancel()

	req := mcp.CallToolRequest{}
	req.Params.Name = search.ToolNameSearchSearchConfigurations
	res, err := s.client.CallTool(ctx, req)
	s.Require().NoError(err, "CallTool: %v", err)
	s.Require().False(res.IsError, "tool error: %v", res.Content)

	text := res.Content[0].(mcp.TextContent).Text
	s.Require().True(strings.HasPrefix(text, "Search configuration search results:\n"), "text = %q; want the Search configuration search results prefix", text)
}

// TestSearchJudgmentsE2E calls SearchJudgmentsTool over the MCP wire.
func (s *E2ESuite) TestSearchJudgmentsE2E() {
	ctx, cancel := context.WithTimeout(s.ctx, 30*1e9)
	defer cancel()

	req := mcp.CallToolRequest{}
	req.Params.Name = search.ToolNameSearchJudgments
	res, err := s.client.CallTool(ctx, req)
	s.Require().NoError(err, "CallTool: %v", err)
	s.Require().False(res.IsError, "tool error: %v", res.Content)

	text := res.Content[0].(mcp.TextContent).Text
	s.Require().True(strings.HasPrefix(text, "Judgment search results:\n"), "text = %q; want the Judgment search results prefix", text)
}

// TestSearchExperimentsE2E calls SearchExperimentsTool over the MCP wire.
func (s *E2ESuite) TestSearchExperimentsE2E() {
	ctx, cancel := context.WithTimeout(s.ctx, 30*1e9)
	defer cancel()

	req := mcp.CallToolRequest{}
	req.Params.Name = search.ToolNameSearchExperiments
	res, err := s.client.CallTool(ctx, req)
	s.Require().NoError(err, "CallTool: %v", err)
	s.Require().False(res.IsError, "tool error: %v", res.Content)

	text := res.Content[0].(mcp.TextContent).Text
	s.Require().True(strings.HasPrefix(text, "Experiment search results:\n"), "text = %q; want the Experiment search results prefix", text)
}

// TestCreateQuerySetE2E calls CreateQuerySetTool over the MCP wire, then deletes it.
func (s *E2ESuite) TestCreateQuerySetE2E() {
	ctx, cancel := context.WithTimeout(s.ctx, 30*1e9)
	defer cancel()

	req := mcp.CallToolRequest{}
	req.Params.Name = search.ToolNameCreateQuerySet
	req.Params.Arguments = map[string]any{
		"name":    "e2e-test-qs",
		"queries": `["q1","q2"]`,
	}
	res, err := s.client.CallTool(ctx, req)
	s.Require().NoError(err, "CallTool: %v", err)
	s.Require().False(res.IsError, "tool error: %v", res.Content)

	text := res.Content[0].(mcp.TextContent).Text
	s.Require().True(strings.HasPrefix(text, "Query set created:\n"), "text = %q; want the Query set created prefix", text)

	// Extract the query set ID for cleanup.
	var resp map[string]any
	err = json.Unmarshal([]byte(strings.TrimPrefix(text, "Query set created:\n")), &resp)
	s.Require().NoError(err, "unmarshal: %v", err)
	qsID, ok := resp["query_set_id"].(string)
	s.Require().True(ok, "response missing query_set_id")

	// Delete the query set.
	delReq := mcp.CallToolRequest{}
	delReq.Params.Name = search.ToolNameDeleteQuerySet
	delReq.Params.Arguments = map[string]any{"query_set_id": qsID}
	delRes, err := s.client.CallTool(ctx, delReq)
	s.Require().NoError(err, "DeleteQuerySet: %v", err)
	s.Require().False(delRes.IsError, "DeleteQuerySet tool error: %v", delRes.Content)
}

// TestCreateSearchConfigurationE2E calls CreateSearchConfigurationTool over the MCP wire, then deletes it.
func (s *E2ESuite) TestCreateSearchConfigurationE2E() {
	ctx, cancel := context.WithTimeout(s.ctx, 30*1e9)
	defer cancel()

	req := mcp.CallToolRequest{}
	req.Params.Name = search.ToolNameCreateSearchConfiguration
	req.Params.Arguments = map[string]any{
		"name":  "e2e-test-sc",
		"index": "dev",
		"query": `{"query":{"match":{"title":"%SearchText%"}}}`,
	}
	res, err := s.client.CallTool(ctx, req)
	s.Require().NoError(err, "CallTool: %v", err)
	s.Require().False(res.IsError, "tool error: %v", res.Content)

	text := res.Content[0].(mcp.TextContent).Text
	s.Require().True(strings.HasPrefix(text, "Search configuration created:\n"), "text = %q; want the Search configuration created prefix", text)

	// Extract the search configuration ID for cleanup.
	var resp map[string]any
	err = json.Unmarshal([]byte(strings.TrimPrefix(text, "Search configuration created:\n")), &resp)
	s.Require().NoError(err, "unmarshal: %v", err)
	scID, ok := resp["search_configuration_id"].(string)
	s.Require().True(ok, "response missing search_configuration_id")

	// Delete the search configuration.
	delReq := mcp.CallToolRequest{}
	delReq.Params.Name = search.ToolNameDeleteSearchConfiguration
	delReq.Params.Arguments = map[string]any{"search_configuration_id": scID}
	delRes, err := s.client.CallTool(ctx, delReq)
	s.Require().NoError(err, "DeleteSearchConfiguration: %v", err)
	s.Require().False(delRes.IsError, "DeleteSearchConfiguration tool error: %v", delRes.Content)
}

// TestCreateJudgmentListE2E calls CreateJudgmentListTool over the MCP wire, then deletes it.
func (s *E2ESuite) TestCreateJudgmentListE2E() {
	ctx, cancel := context.WithTimeout(s.ctx, 30*1e9)
	defer cancel()

	req := mcp.CallToolRequest{}
	req.Params.Name = search.ToolNameCreateJudgmentList
	req.Params.Arguments = map[string]any{
		"name":             "e2e-test-jl",
		"judgment_ratings": `[{"query":"q1","ratings":[{"docId":"d1","rating":3}]}]`,
	}
	res, err := s.client.CallTool(ctx, req)
	s.Require().NoError(err, "CallTool: %v", err)
	s.Require().False(res.IsError, "tool error: %v", res.Content)

	text := res.Content[0].(mcp.TextContent).Text
	s.Require().True(strings.HasPrefix(text, "Judgment created:\n"), "text = %q; want the Judgment created prefix", text)

	// Extract the judgment list ID for cleanup.
	var resp map[string]any
	err = json.Unmarshal([]byte(strings.TrimPrefix(text, "Judgment created:\n")), &resp)
	s.Require().NoError(err, "unmarshal: %v", err)
	jID, ok := resp["judgment_id"].(string)
	s.Require().True(ok, "response missing judgment_id")

	// Delete the judgment list.
	delReq := mcp.CallToolRequest{}
	delReq.Params.Name = search.ToolNameDeleteJudgmentList
	delReq.Params.Arguments = map[string]any{"judgment_id": jID}
	delRes, err := s.client.CallTool(ctx, delReq)
	s.Require().NoError(err, "DeleteJudgmentList: %v", err)
	s.Require().False(delRes.IsError, "DeleteJudgmentList tool error: %v", delRes.Content)
}