package search

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const (
	ToolNameSearchQuerySets            = "SearchQuerySetsTool"
	ToolNameSearchSearchConfigurations = "SearchSearchConfigurationsTool"
	ToolNameSearchJudgments            = "SearchJudgmentsTool"
	ToolNameSearchExperiments          = "SearchExperimentsTool"
)

func toolSearchQuerySets() mcp.Tool              { return mcp.NewTool(ToolNameSearchQuerySets, mcp.WithDescription("stub")) }
func toolSearchSearchConfigurations() mcp.Tool   { return mcp.NewTool(ToolNameSearchSearchConfigurations, mcp.WithDescription("stub")) }
func toolSearchJudgments() mcp.Tool              { return mcp.NewTool(ToolNameSearchJudgments, mcp.WithDescription("stub")) }
func toolSearchExperiments() mcp.Tool            { return mcp.NewTool(ToolNameSearchExperiments, mcp.WithDescription("stub")) }

func toolSearchQuerySetsHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) { return mcp.NewToolResultText("stub"), nil }
func toolSearchSearchConfigurationsHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) { return mcp.NewToolResultText("stub"), nil }
func toolSearchJudgmentsHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) { return mcp.NewToolResultText("stub"), nil }
func toolSearchExperimentsHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) { return mcp.NewToolResultText("stub"), nil }
