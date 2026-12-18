package search

import (
	"context"
	"encoding/json"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameGetQuerySet = "GetQuerySetTool"

// toolGetQuerySet builds the tool definition. The Python GetQuerySetArgs has
// one parameter: query_set_id (string, required).
func toolGetQuerySet() mcp.Tool {
	return mcp.NewTool(ToolNameGetQuerySet,
		mcp.WithDescription("Retrieves a specific query set by ID from the OpenSearch Search Relevance plugin. Query sets are collections of search queries used for relevance testing and evaluation."),
		mcp.WithString("query_set_id",
			mcp.Description("ID of the query set to retrieve"),
			mcp.Required(),
		),
	)
}

// toolGetQuerySetHandler ports Python's get_query_set_tool.
func toolGetQuerySetHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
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

	body, err := c.GetQuerySet(ctx, id)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	formatted, err := format.FormatJSON(json.RawMessage(body))
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	return mcp.NewToolResultText("Query set " + id + ":\n" + formatted), nil
}
