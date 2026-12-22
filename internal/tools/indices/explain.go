package indices

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameExplain = "ExplainTool"

// toolExplain builds the tool definition. The schema mirrors the Python
// generated ExplainTool: index and id are required path parameters (present in
// every endpoint of the group), and the body is required (the generator hard-codes
// it for explain and msearch, tool_generator.py:122-125).
func toolExplain() mcp.Tool {
	return mcp.NewTool(ToolNameExplain,
		mcp.WithDescription("Returns information about why a specific document matches (or doesn't match) a query."),
		mcp.WithString("index",
			mcp.Description("The name of the index containing the document"),
			mcp.Required(),
		),
		mcp.WithString("id",
			mcp.Description("The ID of the document to explain"),
			mcp.Required(),
		),
		mcp.WithAny("body",
			mcp.Description("Request body containing the query to explain."),
			mcp.Required(),
		),
	)
}

// toolExplainHandler ports the Python generated explain tool. The response is
// returned bare (spec §Response and errors), like the other generated tools.
func toolExplainHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 1, Minor: 0, Patch: 0}); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	index, idxErr := requireIndex(tcr)
	if idxErr != nil {
		return idxErr, nil
	}
	id, err := tcr.RequireString("id")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	raw, present := rawBodyField(tcr)
	if !present {
		return mcp.NewToolResultError("'body' field is required: the request body"), nil
	}
	body, err := jsonBody(raw, true)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	resp, err := c.ExplainRaw(ctx, index, id, body)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	return mcp.NewToolResultText(string(resp)), nil
}
