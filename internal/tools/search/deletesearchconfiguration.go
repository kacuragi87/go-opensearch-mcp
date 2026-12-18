package search

import (
	"context"
	"encoding/json"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameDeleteSearchConfiguration = "DeleteSearchConfigurationTool"

// toolDeleteSearchConfiguration builds the tool definition. The Python DeleteSearchConfigurationArgs
// has one parameter: search_configuration_id (string, required).
func toolDeleteSearchConfiguration() mcp.Tool {
	return mcp.NewTool(ToolNameDeleteSearchConfiguration,
		mcp.WithDescription("Deletes a search configuration by ID from OpenSearch using the Search Relevance plugin."),
		mcp.WithString("search_configuration_id",
			mcp.Description("ID of the search configuration to delete"),
			mcp.Required(),
		),
	)
}

// toolDeleteSearchConfigurationHandler ports Python's delete_search_configuration_tool.
func toolDeleteSearchConfigurationHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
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

	body, err := c.DeleteSearchConfiguration(ctx, id)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	formatted, err := format.FormatJSON(json.RawMessage(body))
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	return mcp.NewToolResultText("Search configuration " + id + " deleted:\n" + formatted), nil
}
