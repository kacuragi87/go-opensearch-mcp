package search

import (
	"context"
	"encoding/json"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameDeleteQuerySet = "DeleteQuerySetTool"

// toolDeleteQuerySet builds the tool definition. The Python DeleteQuerySetArgs
// has one parameter: query_set_id (string, required).
func toolDeleteQuerySet() mcp.Tool {
	return mcp.NewTool(ToolNameDeleteQuerySet,
		mcp.WithDescription("Deletes a query set by ID from the OpenSearch Search Relevance plugin."),
		mcp.WithString("query_set_id",
			mcp.Description("ID of the query set to delete"),
			mcp.Required(),
		),
	)
}

// toolDeleteQuerySetHandler ports Python's delete_query_set_tool.
func toolDeleteQuerySetHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 3, Minor: 1, Patch: 0}); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	id, err := tcr.RequireString("query_set_id")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	body, err := c.DeleteQuerySet(ctx, id)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	formatted, err := format.FormatJSON(json.RawMessage(body))
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	return mcp.NewToolResultText("Query set " + id + " deleted:\n" + formatted), nil
}
