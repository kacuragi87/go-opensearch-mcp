package search

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// The NewXxx constructors expose each search tool to the central registry
// (internal/tools), which builds ToolSpecs around them — the registry must not
// be imported from here (import cycle), so a constructor returns only
// (mcp.Tool, mcpgo.ToolHandlerFunc). The group has no settings, so every
// constructor takes only the client. The read/write classification is registry
// ToolSpec metadata, not domain code.

// NewGetQuerySet builds the GetQuerySetTool definition and handler.
func NewGetQuerySet(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolGetQuerySet()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetQuerySetHandler(ctx, c, tcr)
	}
}

// NewCreateQuerySet builds the CreateQuerySetTool definition and handler.
func NewCreateQuerySet(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolCreateQuerySet()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolCreateQuerySetHandler(ctx, c, tcr)
	}
}

// NewSampleQuerySet builds the SampleQuerySetTool definition and handler.
func NewSampleQuerySet(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolSampleQuerySet()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolSampleQuerySetHandler(ctx, c, tcr)
	}
}

// NewDeleteQuerySet builds the DeleteQuerySetTool definition and handler.
func NewDeleteQuerySet(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolDeleteQuerySet()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolDeleteQuerySetHandler(ctx, c, tcr)
	}
}

// NewGetExperiment builds the GetExperimentTool definition and handler.
func NewGetExperiment(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolGetExperiment()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetExperimentHandler(ctx, c, tcr)
	}
}

// NewCreateExperiment builds the CreateExperimentTool definition and handler.
func NewCreateExperiment(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolCreateExperiment()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolCreateExperimentHandler(ctx, c, tcr)
	}
}

// NewDeleteExperiment builds the DeleteExperimentTool definition and handler.
func NewDeleteExperiment(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolDeleteExperiment()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolDeleteExperimentHandler(ctx, c, tcr)
	}
}

// NewGetJudgmentList builds the GetJudgmentListTool definition and handler.
func NewGetJudgmentList(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolGetJudgmentList()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetJudgmentListHandler(ctx, c, tcr)
	}
}

// NewCreateJudgmentList builds the CreateJudgmentListTool definition and handler.
func NewCreateJudgmentList(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolCreateJudgmentList()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolCreateJudgmentListHandler(ctx, c, tcr)
	}
}

// NewCreateUBIJudgmentList builds the CreateUBIJudgmentListTool definition and handler.
func NewCreateUBIJudgmentList(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolCreateUBIJudgmentList()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolCreateUBIJudgmentListHandler(ctx, c, tcr)
	}
}

// NewCreateLLMJudgmentList builds the CreateLLMJudgmentListTool definition and handler.
func NewCreateLLMJudgmentList(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolCreateLLMJudgmentList()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolCreateLLMJudgmentListHandler(ctx, c, tcr)
	}
}

// NewDeleteJudgmentList builds the DeleteJudgmentListTool definition and handler.
func NewDeleteJudgmentList(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolDeleteJudgmentList()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolDeleteJudgmentListHandler(ctx, c, tcr)
	}
}

// NewCreateSearchConfiguration builds the CreateSearchConfigurationTool definition and handler.
func NewCreateSearchConfiguration(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolCreateSearchConfiguration()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolCreateSearchConfigurationHandler(ctx, c, tcr)
	}
}

// NewGetSearchConfiguration builds the GetSearchConfigurationTool definition and handler.
func NewGetSearchConfiguration(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolGetSearchConfiguration()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetSearchConfigurationHandler(ctx, c, tcr)
	}
}

// NewDeleteSearchConfiguration builds the DeleteSearchConfigurationTool definition and handler.
func NewDeleteSearchConfiguration(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolDeleteSearchConfiguration()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolDeleteSearchConfigurationHandler(ctx, c, tcr)
	}
}

// NewSearchQuerySets builds the SearchQuerySetsTool definition and handler.
func NewSearchQuerySets(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolSearchQuerySets()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolSearchQuerySetsHandler(ctx, c, tcr)
	}
}

// NewSearchSearchConfigurations builds the SearchSearchConfigurationsTool definition and handler.
func NewSearchSearchConfigurations(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolSearchSearchConfigurations()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolSearchSearchConfigurationsHandler(ctx, c, tcr)
	}
}

// NewSearchJudgments builds the SearchJudgmentsTool definition and handler.
func NewSearchJudgments(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolSearchJudgments()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolSearchJudgmentsHandler(ctx, c, tcr)
	}
}

// NewSearchExperiments builds the SearchExperimentsTool definition and handler.
func NewSearchExperiments(c *client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolSearchExperiments()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolSearchExperimentsHandler(ctx, c, tcr)
	}
}
