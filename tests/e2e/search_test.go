package e2e

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	search "github.com/kacuragi87/go-opensearch-mcp/internal/tools/search"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

// TestSearchQuerySetsE2E calls SearchQuerySetsTool over the MCP wire.
func (s *E2ESuite) TestSearchQuerySetsE2E() {
	ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second) // 30s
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
	ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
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
	ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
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
	ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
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
	ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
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
	ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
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
	ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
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

// TestGetQuerySetE2E calls GetQuerySetTool over the MCP wire.
func (s *E2ESuite) TestGetQuerySetE2E() {
	ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
	defer cancel()

	// Create a query set first.
	createReq := mcp.CallToolRequest{}
	createReq.Params.Name = search.ToolNameCreateQuerySet
	createReq.Params.Arguments = map[string]any{
		"name":    "e2e-test-get-qs",
		"queries": `["q1"]`,
	}
	createRes, err := s.client.CallTool(ctx, createReq)
	s.Require().NoError(err, "CreateQuerySet: %v", err)
	s.Require().False(createRes.IsError, "CreateQuerySet tool error: %v", createRes.Content)

	var createResp map[string]any
	err = json.Unmarshal([]byte(strings.TrimPrefix(createRes.Content[0].(mcp.TextContent).Text, "Query set created:\n")), &createResp)
	s.Require().NoError(err, "unmarshal: %v", err)
	qsID, ok := createResp["query_set_id"].(string)
	s.Require().True(ok, "response missing query_set_id")

	// Get the query set.
	req := mcp.CallToolRequest{}
	req.Params.Name = search.ToolNameGetQuerySet
	req.Params.Arguments = map[string]any{"query_set_id": qsID}
	res, err := s.client.CallTool(ctx, req)
	s.Require().NoError(err, "CallTool: %v", err)
	s.Require().False(res.IsError, "tool error: %v", res.Content)

	text := res.Content[0].(mcp.TextContent).Text
	s.Require().True(strings.HasPrefix(text, "Query set "+qsID+":\n"), "text = %q; want the Query set prefix", text)

	// Cleanup.
	delReq := mcp.CallToolRequest{}
	delReq.Params.Name = search.ToolNameDeleteQuerySet
	delReq.Params.Arguments = map[string]any{"query_set_id": qsID}
	delRes, err := s.client.CallTool(ctx, delReq)
	s.Require().NoError(err, "DeleteQuerySet: %v", err)
	s.Require().False(delRes.IsError, "DeleteQuerySet tool error: %v", delRes.Content)
}

// TestGetSearchConfigurationE2E calls GetSearchConfigurationTool over the MCP wire.
func (s *E2ESuite) TestGetSearchConfigurationE2E() {
	ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
	defer cancel()

	// Create a search configuration first.
	createReq := mcp.CallToolRequest{}
	createReq.Params.Name = search.ToolNameCreateSearchConfiguration
	createReq.Params.Arguments = map[string]any{
		"name":  "e2e-test-get-sc",
		"index": "dev",
		"query": `{"query":{"match":{"title":"%SearchText%"}}}`,
	}
	createRes, err := s.client.CallTool(ctx, createReq)
	s.Require().NoError(err, "CreateSearchConfiguration: %v", err)
	s.Require().False(createRes.IsError, "CreateSearchConfiguration tool error: %v", createRes.Content)

	var createResp map[string]any
	err = json.Unmarshal([]byte(strings.TrimPrefix(createRes.Content[0].(mcp.TextContent).Text, "Search configuration created:\n")), &createResp)
	s.Require().NoError(err, "unmarshal: %v", err)
	scID, ok := createResp["search_configuration_id"].(string)
	s.Require().True(ok, "response missing search_configuration_id")

	// Get the search configuration.
	req := mcp.CallToolRequest{}
	req.Params.Name = search.ToolNameGetSearchConfiguration
	req.Params.Arguments = map[string]any{"search_configuration_id": scID}
	res, err := s.client.CallTool(ctx, req)
	s.Require().NoError(err, "CallTool: %v", err)
	s.Require().False(res.IsError, "tool error: %v", res.Content)

	text := res.Content[0].(mcp.TextContent).Text
	s.Require().True(strings.HasPrefix(text, "Search configuration "+scID+":\n"), "text = %q; want the Search configuration prefix", text)

	// Cleanup.
	delReq := mcp.CallToolRequest{}
	delReq.Params.Name = search.ToolNameDeleteSearchConfiguration
	delReq.Params.Arguments = map[string]any{"search_configuration_id": scID}
	delRes, err := s.client.CallTool(ctx, delReq)
	s.Require().NoError(err, "DeleteSearchConfiguration: %v", err)
	s.Require().False(delRes.IsError, "DeleteSearchConfiguration tool error: %v", delRes.Content)
}

// TestGetJudgmentListE2E calls GetJudgmentListTool over the MCP wire.
func (s *E2ESuite) TestGetJudgmentListE2E() {
	ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
	defer cancel()

	// Create a judgment list first.
	createReq := mcp.CallToolRequest{}
	createReq.Params.Name = search.ToolNameCreateJudgmentList
	createReq.Params.Arguments = map[string]any{
		"name":             "e2e-test-get-jl",
		"judgment_ratings": `[{"query":"q1","ratings":[{"docId":"d1","rating":3}]}]`,
	}
	createRes, err := s.client.CallTool(ctx, createReq)
	s.Require().NoError(err, "CreateJudgmentList: %v", err)
	s.Require().False(createRes.IsError, "CreateJudgmentList tool error: %v", createRes.Content)

	var createResp map[string]any
	err = json.Unmarshal([]byte(strings.TrimPrefix(createRes.Content[0].(mcp.TextContent).Text, "Judgment created:\n")), &createResp)
	s.Require().NoError(err, "unmarshal: %v", err)
	jID, ok := createResp["judgment_id"].(string)
	s.Require().True(ok, "response missing judgment_id")

	// Get the judgment list.
	req := mcp.CallToolRequest{}
	req.Params.Name = search.ToolNameGetJudgmentList
	req.Params.Arguments = map[string]any{"judgment_id": jID}
	res, err := s.client.CallTool(ctx, req)
	s.Require().NoError(err, "CallTool: %v", err)
	s.Require().False(res.IsError, "tool error: %v", res.Content)

	text := res.Content[0].(mcp.TextContent).Text
	s.Require().True(strings.HasPrefix(text, "Judgment list: "+jID+":\n"), "text = %q; want the Judgment list prefix", text)

	// Cleanup.
	delReq := mcp.CallToolRequest{}
	delReq.Params.Name = search.ToolNameDeleteJudgmentList
	delReq.Params.Arguments = map[string]any{"judgment_id": jID}
	delRes, err := s.client.CallTool(ctx, delReq)
	s.Require().NoError(err, "DeleteJudgmentList: %v", err)
	s.Require().False(delRes.IsError, "DeleteJudgmentList tool error: %v", delRes.Content)
}

// TestSampleQuerySetE2E calls SampleQuerySetTool over the MCP wire.
// SampleQuerySet requires UBI (User Behavior Insights) indices to be populated,
// which the e2e testcontainer does not have. This test is skipped in e2e;
// it is covered by the gated integration test (IT_OPENSEARCH_URL) when the
// cluster has UBI data.
func (s *E2ESuite) TestSampleQuerySetE2E() {
	s.T().Skip("SampleQuerySet requires UBI indices; covered by integration test")
}
