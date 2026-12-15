package search

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const (
	ToolNameGetExperiment              = "GetExperimentTool"
	ToolNameCreateExperiment           = "CreateExperimentTool"
	ToolNameDeleteExperiment           = "DeleteExperimentTool"
	ToolNameGetJudgmentList            = "GetJudgmentListTool"
	ToolNameCreateJudgmentList         = "CreateJudgmentListTool"
	ToolNameCreateUBIJudgmentList      = "CreateUBIJudgmentListTool"
	ToolNameCreateLLMJudgmentList      = "CreateLLMJudgmentListTool"
	ToolNameDeleteJudgmentList         = "DeleteJudgmentListTool"
	ToolNameCreateSearchConfiguration  = "CreateSearchConfigurationTool"
	ToolNameGetSearchConfiguration     = "GetSearchConfigurationTool"
	ToolNameDeleteSearchConfiguration  = "DeleteSearchConfigurationTool"
	ToolNameSearchQuerySets            = "SearchQuerySetsTool"
	ToolNameSearchSearchConfigurations = "SearchSearchConfigurationsTool"
	ToolNameSearchJudgments            = "SearchJudgmentsTool"
	ToolNameSearchExperiments          = "SearchExperimentsTool"
)

func toolGetExperiment() mcp.Tool                { return mcp.NewTool(ToolNameGetExperiment, mcp.WithDescription("stub")) }
func toolCreateExperiment() mcp.Tool             { return mcp.NewTool(ToolNameCreateExperiment, mcp.WithDescription("stub")) }
func toolDeleteExperiment() mcp.Tool             { return mcp.NewTool(ToolNameDeleteExperiment, mcp.WithDescription("stub")) }
func toolGetJudgmentList() mcp.Tool              { return mcp.NewTool(ToolNameGetJudgmentList, mcp.WithDescription("stub")) }
func toolCreateJudgmentList() mcp.Tool           { return mcp.NewTool(ToolNameCreateJudgmentList, mcp.WithDescription("stub")) }
func toolCreateUBIJudgmentList() mcp.Tool        { return mcp.NewTool(ToolNameCreateUBIJudgmentList, mcp.WithDescription("stub")) }
func toolCreateLLMJudgmentList() mcp.Tool        { return mcp.NewTool(ToolNameCreateLLMJudgmentList, mcp.WithDescription("stub")) }
func toolDeleteJudgmentList() mcp.Tool           { return mcp.NewTool(ToolNameDeleteJudgmentList, mcp.WithDescription("stub")) }
func toolCreateSearchConfiguration() mcp.Tool    { return mcp.NewTool(ToolNameCreateSearchConfiguration, mcp.WithDescription("stub")) }
func toolGetSearchConfiguration() mcp.Tool       { return mcp.NewTool(ToolNameGetSearchConfiguration, mcp.WithDescription("stub")) }
func toolDeleteSearchConfiguration() mcp.Tool    { return mcp.NewTool(ToolNameDeleteSearchConfiguration, mcp.WithDescription("stub")) }
func toolSearchQuerySets() mcp.Tool              { return mcp.NewTool(ToolNameSearchQuerySets, mcp.WithDescription("stub")) }
func toolSearchSearchConfigurations() mcp.Tool   { return mcp.NewTool(ToolNameSearchSearchConfigurations, mcp.WithDescription("stub")) }
func toolSearchJudgments() mcp.Tool              { return mcp.NewTool(ToolNameSearchJudgments, mcp.WithDescription("stub")) }
func toolSearchExperiments() mcp.Tool            { return mcp.NewTool(ToolNameSearchExperiments, mcp.WithDescription("stub")) }

func toolGetExperimentHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) { return mcp.NewToolResultText("stub"), nil }
func toolCreateExperimentHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) { return mcp.NewToolResultText("stub"), nil }
func toolDeleteExperimentHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) { return mcp.NewToolResultText("stub"), nil }
func toolGetJudgmentListHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) { return mcp.NewToolResultText("stub"), nil }
func toolCreateJudgmentListHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) { return mcp.NewToolResultText("stub"), nil }
func toolCreateUBIJudgmentListHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) { return mcp.NewToolResultText("stub"), nil }
func toolCreateLLMJudgmentListHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) { return mcp.NewToolResultText("stub"), nil }
func toolDeleteJudgmentListHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) { return mcp.NewToolResultText("stub"), nil }
func toolCreateSearchConfigurationHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) { return mcp.NewToolResultText("stub"), nil }
func toolGetSearchConfigurationHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) { return mcp.NewToolResultText("stub"), nil }
func toolDeleteSearchConfigurationHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) { return mcp.NewToolResultText("stub"), nil }
func toolSearchQuerySetsHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) { return mcp.NewToolResultText("stub"), nil }
func toolSearchSearchConfigurationsHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) { return mcp.NewToolResultText("stub"), nil }
func toolSearchJudgmentsHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) { return mcp.NewToolResultText("stub"), nil }
func toolSearchExperimentsHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) { return mcp.NewToolResultText("stub"), nil }
