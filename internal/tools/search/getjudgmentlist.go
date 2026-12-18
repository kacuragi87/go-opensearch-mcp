package search

import (
	"context"
	"encoding/json"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameGetJudgmentList = "GetJudgmentListTool"

// toolGetJudgmentList builds the tool definition. The Python GetJudgmentListArgs
// has one parameter: judgment_id (string, required).
func toolGetJudgmentList() mcp.Tool {
	return mcp.NewTool(ToolNameGetJudgmentList,
		mcp.WithDescription("Retrieves a specific judgment list by ID from the OpenSearch Search Relevance plugin."),
		mcp.WithString("judgment_id",
			mcp.Description("ID of the judgment list to retrieve"),
			mcp.Required(),
		),
	)
}

// toolGetJudgmentListHandler ports Python's get_judgment_list_tool.
func toolGetJudgmentListHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 3, Minor: 1, Patch: 0}); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	id, err := tcr.RequireString("judgment_id")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	body, err := c.GetJudgmentList(ctx, id)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	formatted, err := format.FormatJSON(json.RawMessage(body))
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	return mcp.NewToolResultText("Judgment list: " + id + ":\n" + formatted), nil
}
