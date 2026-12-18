package search

import (
	"context"
	"encoding/json"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameDeleteJudgmentList = "DeleteJudgmentListTool"

// toolDeleteJudgmentList builds the tool definition. The Python DeleteJudgmentListArgs
// has one parameter: judgment_id (string, required).
func toolDeleteJudgmentList() mcp.Tool {
	return mcp.NewTool(ToolNameDeleteJudgmentList,
		mcp.WithDescription("Deletes a judgment list by ID from the OpenSearch Search Relevance plugin."),
		mcp.WithString("judgment_id",
			mcp.Description("ID of the judgment list to delete"),
			mcp.Required(),
		),
	)
}

// toolDeleteJudgmentListHandler ports Python's delete_judgment_list_tool.
func toolDeleteJudgmentListHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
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

	body, err := c.DeleteJudgmentList(ctx, id)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	formatted, err := format.FormatJSON(json.RawMessage(body))
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	return mcp.NewToolResultText("Judgment list " + id + " deleted:\n" + formatted), nil
}
