package core

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNamePPLQuery = "PPLQueryTool"

// toolPPLQuery builds the tool definition. The schema mirrors the Python
// PplQueryArgs: query (string, required), format (string, default "jdbc").
func toolPPLQuery() mcp.Tool {
	return mcp.NewTool(ToolNamePPLQuery,
		mcp.WithDescription("Executes a PPL (Piped Processing Language) query against OpenSearch. PPL provides a pipe-based syntax for querying data: source=<index> | <command> | <command>. Supports filtering (where), aggregation (stats), sorting (sort), deduplication (dedup), field selection (fields), and more. Useful for log analytics and exploratory data analysis."),
		mcp.WithString("query",
			mcp.Description("The PPL (Piped Processing Language) query to execute. PPL uses a pipe syntax: source=<index> | <command> | <command>. Examples: \"source=my_index | where status=200 | stats count() by host\", \"source=logs-* | where timestamp > '2024-01-01' | sort - timestamp | head 20\""),
			mcp.Required(),
		),
		mcp.WithString("format",
			mcp.Description("Response format: \"jdbc\" (default, tabular JSON with schema+datarows), \"csv\", or \"raw\" (pipe-delimited text)."),
			mcp.DefaultString("jdbc"),
		),
	)
}

// toolPPLQueryHandler ports Python's ppl_query_tool. The endpoint requires
// OpenSearch 2.0+ (Python's TOOL_REGISTRY min_version).
func toolPPLQueryHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 2, Minor: 0, Patch: 0}); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	query := tcr.GetString("query", "")
	pplFormat := tcr.GetString("format", "jdbc")

	body, err := c.PPLQueryRaw(ctx, query, pplFormat)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	// Raw bytes are the cluster's reply verbatim; csv/raw answer text, which
	// the raw bytes carry (Python's transport may surface it through the
	// error path — the endpoint behaviour is what is pinned, not that path).
	return mcp.NewToolResultText("PPL query results:\n" + string(body)), nil
}
