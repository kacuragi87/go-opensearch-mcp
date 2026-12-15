package search

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// Register wires the search-domain tools into the server. The group has
// no settings, so there is no cfg: every tool's parameters are call arguments.
func Register(s *mcpgo.MCPServer, c *client.Client) {
	s.AddTool(toolGetQuerySet(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetQuerySetHandler(ctx, c, tcr)
	})
	s.AddTool(toolCreateQuerySet(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolCreateQuerySetHandler(ctx, c, tcr)
	})
	s.AddTool(toolSampleQuerySet(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolSampleQuerySetHandler(ctx, c, tcr)
	})
	s.AddTool(toolDeleteQuerySet(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolDeleteQuerySetHandler(ctx, c, tcr)
	})
	s.AddTool(toolGetExperiment(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetExperimentHandler(ctx, c, tcr)
	})
	s.AddTool(toolCreateExperiment(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolCreateExperimentHandler(ctx, c, tcr)
	})
	s.AddTool(toolDeleteExperiment(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolDeleteExperimentHandler(ctx, c, tcr)
	})
	s.AddTool(toolGetJudgmentList(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetJudgmentListHandler(ctx, c, tcr)
	})
	s.AddTool(toolCreateJudgmentList(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolCreateJudgmentListHandler(ctx, c, tcr)
	})
	s.AddTool(toolCreateUBIJudgmentList(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolCreateUBIJudgmentListHandler(ctx, c, tcr)
	})
	s.AddTool(toolCreateLLMJudgmentList(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolCreateLLMJudgmentListHandler(ctx, c, tcr)
	})
	s.AddTool(toolDeleteJudgmentList(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolDeleteJudgmentListHandler(ctx, c, tcr)
	})
	s.AddTool(toolCreateSearchConfiguration(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolCreateSearchConfigurationHandler(ctx, c, tcr)
	})
	s.AddTool(toolGetSearchConfiguration(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetSearchConfigurationHandler(ctx, c, tcr)
	})
	s.AddTool(toolDeleteSearchConfiguration(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolDeleteSearchConfigurationHandler(ctx, c, tcr)
	})
	s.AddTool(toolSearchQuerySets(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolSearchQuerySetsHandler(ctx, c, tcr)
	})
	s.AddTool(toolSearchSearchConfigurations(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolSearchSearchConfigurationsHandler(ctx, c, tcr)
	})
	s.AddTool(toolSearchJudgments(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolSearchJudgmentsHandler(ctx, c, tcr)
	})
	s.AddTool(toolSearchExperiments(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolSearchExperimentsHandler(ctx, c, tcr)
	})
}
