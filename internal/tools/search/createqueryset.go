package search

import (
	"context"
	"encoding/json"
	"fmt"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameCreateQuerySet = "CreateQuerySetTool"

// toolCreateQuerySet builds the tool definition. The Python CreateQuerySetArgs
// has: name (string, required), queries (string, required — JSON array),
// description (string, optional).
func toolCreateQuerySet() mcp.Tool {
	return mcp.NewTool(ToolNameCreateQuerySet,
		mcp.WithDescription("Creates a new query set in the OpenSearch Search Relevance plugin by providing a list of queries. Query sets are used for relevance testing and evaluation."),
		mcp.WithString("name",
			mcp.Description("Name of the query set"),
			mcp.Required(),
		),
		mcp.WithString("queries",
			mcp.Description("JSON array of queries, e.g. [\"query1\", \"query2\"] or [{\"queryText\": \"query1\"}]"),
			mcp.Required(),
		),
		mcp.WithString("description",
			mcp.Description("Optional description of the query set"),
		),
	)
}

// toolCreateQuerySetHandler ports Python's create_query_set_tool.
func toolCreateQuerySetHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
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
	queriesStr, err := tcr.RequireString("queries")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	description := tcr.GetString("description", "")

	// Validate queries is a JSON array (Python's json.loads + isinstance(list)).
	var queries []any
	if err := json.Unmarshal([]byte(queriesStr), &queries); err != nil {
		return mcp.NewToolResultError("queries must be a JSON array: " + err.Error()), nil
	}
	if queries == nil {
		return mcp.NewToolResultError("queries must be a JSON array: null"), nil
	}

	// Build querySetQueries: each string becomes {"queryText": str}, each dict
	// with queryText is kept as-is (whole dict), dicts without queryText and
	// non-dicts become {"queryText": str(q)} (Python helper.py:408-415).
	querySetQueries := make([]any, 0, len(queries))
	for _, q := range queries {
		switch v := q.(type) {
		case string:
			querySetQueries = append(querySetQueries, map[string]any{"queryText": v})
		case map[string]any:
			if _, ok := v["queryText"]; ok {
				// Keep the whole dict as-is (Python appends the whole dict).
				querySetQueries = append(querySetQueries, v)
			} else {
				querySetQueries = append(querySetQueries, map[string]any{"queryText": fmt.Sprint(v)})
			}
		default:
			querySetQueries = append(querySetQueries, map[string]any{"queryText": fmt.Sprint(q)})
		}
	}

	desc := description
	if desc == "" {
		desc = "Query set: " + name
	}
	body := map[string]any{
		"name":            name,
		"description":     desc,
		"sampling":        "manual",
		"querySetQueries": querySetQueries,
	}
	bodyJSON, err := json.Marshal(body)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	resp, err := c.CreateQuerySet(ctx, bodyJSON)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	formatted, err := format.FormatJSON(json.RawMessage(resp))
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	return mcp.NewToolResultText("Query set created:\n" + formatted), nil
}
