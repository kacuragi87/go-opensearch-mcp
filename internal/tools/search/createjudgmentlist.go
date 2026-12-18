package search

import (
	"context"
	"encoding/json"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameCreateJudgmentList = "CreateJudgmentListTool"

// toolCreateJudgmentList builds the tool definition. The Python CreateJudgmentListArgs
// has: name (string, required), judgment_ratings (string, required — JSON array),
// description (string, optional).
func toolCreateJudgmentList() mcp.Tool {
	return mcp.NewTool(ToolNameCreateJudgmentList,
		mcp.WithDescription("Creates a judgment list with manual relevance ratings."),
		mcp.WithString("name",
			mcp.Description("Name of the judgment list"),
			mcp.Required(),
		),
		mcp.WithString("judgment_ratings",
			mcp.Description("JSON array of query-ratings objects. Each object must have \"query\" (string) and \"ratings\" (array of {\"docId\": string, \"rating\": number}). Example: [{\"query\": \"laptop\", \"ratings\": [{\"docId\": \"doc1\", \"rating\": 3}, {\"docId\": \"doc2\", \"rating\": 1}]}]"),
			mcp.Required(),
		),
		mcp.WithString("description",
			mcp.Description("Optional description of the judgment list"),
		),
	)
}

// toolCreateJudgmentListHandler ports Python's create_judgment_list_tool.
func toolCreateJudgmentListHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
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
	ratingsStr, err := tcr.RequireString("judgment_ratings")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	description := tcr.GetString("description", "")

	// Validate judgment_ratings is a JSON array.
	var ratings []any
	if err := json.Unmarshal([]byte(ratingsStr), &ratings); err != nil {
		return mcp.NewToolResultError("judgment_ratings must be a JSON array: " + err.Error()), nil
	}
	if ratings == nil {
		return mcp.NewToolResultError("judgment_ratings must be a JSON array: null"), nil
	}

	body := map[string]any{
		"name":            name,
		"type":            "IMPORT_JUDGMENT",
		"judgmentRatings": ratings,
	}
	if description != "" {
		body["description"] = description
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
	return mcp.NewToolResultText("Judgment created:\n" + formatted), nil
}
