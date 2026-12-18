package search

import (
	"context"
	"encoding/json"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameCreateSearchConfiguration = "CreateSearchConfigurationTool"

// toolCreateSearchConfiguration builds the tool definition. The Python CreateSearchConfigurationArgs
// has: name (string, required), index (string, required), query (string, required — JSON string).
func toolCreateSearchConfiguration() mcp.Tool {
	return mcp.NewTool(ToolNameCreateSearchConfiguration,
		mcp.WithDescription("Creates a new search configuration in OpenSearch using the Search Relevance plugin. The query must be an OpenSearch DSL JSON string with %SearchText% as the search placeholder."),
		mcp.WithString("name",
			mcp.Description("Name of the search configuration"),
			mcp.Required(),
		),
		mcp.WithString("index",
			mcp.Description("The index to search"),
			mcp.Required(),
		),
		mcp.WithString("query",
			mcp.Description("The search query in OpenSearch DSL format, provided as a JSON string. Use %SearchText% as a placeholder for the search term, e.g. '{\"query\":{\"match\":{\"title\":\"%SearchText%\"}}}'"),
			mcp.Required(),
		),
	)
}

// toolCreateSearchConfigurationHandler ports Python's create_search_configuration_tool.
func toolCreateSearchConfigurationHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 3, Minor: 1, Patch: 0}); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	name, err := tcr.RequireString("name")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	index, err := tcr.RequireString("index")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	query, err := tcr.RequireString("query")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	// Validate query is valid JSON (Python's validate_json_string).
	if !json.Valid([]byte(query)) {
		return mcp.NewToolResultError("query is not valid JSON"), nil
	}

	// Build body: query must remain a JSON string, not a dict (Python's comment).
	body := map[string]any{
		"name":  name,
		"index": index,
		"query": query, // JSON string, not parsed
	}
	bodyJSON, err := json.Marshal(body)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	resp, err := c.CreateSearchConfiguration(ctx, bodyJSON)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	formatted, err := format.FormatJSON(json.RawMessage(resp))
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	return mcp.NewToolResultText("Search configuration created:\n" + formatted), nil
}
