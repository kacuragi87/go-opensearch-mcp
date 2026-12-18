package search

import (
	"context"
	"encoding/json"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameCreateUBIJudgmentList = "CreateUBIJudgmentListTool"

// toolCreateUBIJudgmentList builds the tool definition. The Python CreateUBIJudgmentListArgs
// has: name (string, required), click_model (string, required), max_rank (int, default 20),
// start_date (string, optional), end_date (string, optional).
func toolCreateUBIJudgmentList() mcp.Tool {
	return mcp.NewTool(ToolNameCreateUBIJudgmentList,
		mcp.WithDescription("Creates a judgment list by mining relevance signals from UBI click data."),
		mcp.WithString("name",
			mcp.Description("Name of the judgment list"),
			mcp.Required(),
		),
		mcp.WithString("click_model",
			mcp.Description("Click model used to derive relevance from UBI click data. Common value: \"coec\" (Clicks Over Expected Clicks)"),
			mcp.Required(),
		),
		mcp.WithNumber("max_rank",
			mcp.Description("Maximum rank position to consider when computing click signals (default: 20)"),
			mcp.DefaultNumber(20),
			mcp.Min(1),
		),
		mcp.WithString("start_date",
			mcp.Description("Start date for UBI event filtering in ISO format (YYYY-MM-DD)"),
		),
		mcp.WithString("end_date",
			mcp.Description("End date for UBI event filtering in ISO format (YYYY-MM-DD)"),
		),
	)
}

// toolCreateUBIJudgmentListHandler ports Python's create_ubi_judgment_list_tool.
func toolCreateUBIJudgmentListHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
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
	clickModel, err := tcr.RequireString("click_model")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	maxRank := int(tcr.GetFloat("max_rank", 20))
	startDate := tcr.GetString("start_date", "")
	endDate := tcr.GetString("end_date", "")

	body := map[string]any{
		"name":       name,
		"type":       "UBI_JUDGMENT",
		"clickModel": clickModel,
		"maxRank":    maxRank,
	}
	if startDate != "" {
		body["startDate"] = startDate
	}
	if endDate != "" {
		body["endDate"] = endDate
	}

	bodyJSON, err := json.Marshal(body)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	resp, err := c.CreateJudgmentList(ctx, bodyJSON)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	formatted, err := format.FormatJSON(json.RawMessage(resp))
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	return mcp.NewToolResultText("UBI judgment created:\n" + formatted), nil
}
