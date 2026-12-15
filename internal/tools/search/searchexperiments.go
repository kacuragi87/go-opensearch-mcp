package search

import (
	"context"
	"encoding/json"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameSearchExperiments = "SearchExperimentsTool"

// toolSearchExperiments builds the tool definition. The Python SearchExperimentsArgs
// has one parameter: query_body (optional — OpenSearch query DSL body).
func toolSearchExperiments() mcp.Tool {
	return mcp.NewTool(ToolNameSearchExperiments,
		mcp.WithDescription("Searches experiments in the OpenSearch Search Relevance plugin using OpenSearch query DSL. Accepts a full query DSL body to filter, sort, and paginate results. Returns all experiments when called without a query body."),
		mcp.WithString("query_body",
			mcp.Description("OpenSearch query DSL body to filter, sort, and paginate results. Defaults to {\"query\": {\"match_all\": {}}} if not provided. Example: {\"query\": {\"match\": {\"name\": \"my-experiment\"}}, \"size\": 20}"),
		),
	)
}

// toolSearchExperimentsHandler ports Python's search_experiments_tool.
func toolSearchExperimentsHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 3, Minor: 5, Patch: 0}); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	queryBody := tcr.GetString("query_body", `{"query":{"match_all":{}}}`)
	if !json.Valid([]byte(queryBody)) {
		return mcp.NewToolResultError("query_body is not valid JSON"), nil
	}

	body, err := c.SearchExperiments(ctx, []byte(queryBody))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	formatted, err := format.FormatJSON(json.RawMessage(body))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return mcp.NewToolResultText("Experiment search results:\n" + formatted), nil
}
