package search

import (
	"context"
	"encoding/json"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameGetSearchConfiguration = "GetSearchConfigurationTool"

// toolGetSearchConfiguration builds the tool definition. The Python GetSearchConfigurationArgs
// has one parameter: search_configuration_id (string, required).
func toolGetSearchConfiguration() mcp.Tool {
	return mcp.NewTool(ToolNameGetSearchConfiguration,
		mcp.WithDescription("Retrieves a specific search configuration by ID from OpenSearch using the Search Relevance plugin."),
		mcp.WithString("search_configuration_id",
			mcp.Description("ID of the search configuration to retrieve"),
			mcp.Required(),
		),
	)
}

// toolGetSearchConfigurationHandler ports Python's get_search_configuration_tool.
func toolGetSearchConfigurationHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 3, Minor: 1, Patch: 0}); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	id, err := tcr.RequireString("search_configuration_id")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	body, err := c.GetSearchConfiguration(ctx, id)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	formatted, err := format.FormatJSON(json.RawMessage(body))
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	return mcp.NewToolResultText("Search configuration " + id + ":\n" + formatted), nil
}
