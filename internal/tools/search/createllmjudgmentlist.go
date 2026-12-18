package search

import (
	"context"
	"encoding/json"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameCreateLLMJudgmentList = "CreateLLMJudgmentListTool"

// toolCreateLLMJudgmentList builds the tool definition. The Python CreateLLMJudgmentListArgs
// has: name (string, required), query_set_id (string, required),
// search_configuration_id (string, required), model_id (string, required),
// size (int, default 5), context_fields (string, optional — JSON array, default "[]").
func toolCreateLLMJudgmentList() mcp.Tool {
	return mcp.NewTool(ToolNameCreateLLMJudgmentList,
		mcp.WithDescription("Creates a judgment list using an LLM model via the Search Relevance plugin. For each query in the query set, the top k documents are retrieved using the specified search configuration and rated by the LLM model."),
		mcp.WithString("name",
			mcp.Description("Name of the judgment list"),
			mcp.Required(),
		),
		mcp.WithString("query_set_id",
			mcp.Description("ID of the query set to use for generating judgments"),
			mcp.Required(),
		),
		mcp.WithString("search_configuration_id",
			mcp.Description("ID of the search configuration that defines how documents are retrieved"),
			mcp.Required(),
		),
		mcp.WithString("model_id",
			mcp.Description("ID of the ML Commons model connector used to generate LLM relevance ratings"),
			mcp.Required(),
		),
		mcp.WithNumber("size",
			mcp.Description("Number of top documents to retrieve per query for rating (default: 5)"),
			mcp.DefaultNumber(5),
			mcp.Min(1),
		),
		mcp.WithString("context_fields",
			mcp.Description("JSON array of document field names to include as context for the LLM, e.g. [\"title\", \"description\"]. Defaults to all fields."),
			mcp.DefaultString("[]"),
		),
	)
}

// toolCreateLLMJudgmentListHandler ports Python's create_llm_judgment_list_tool.
func toolCreateLLMJudgmentListHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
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
	querySetID, err := tcr.RequireString("query_set_id")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	searchConfigID, err := tcr.RequireString("search_configuration_id")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	modelID, err := tcr.RequireString("model_id")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	size := int(tcr.GetFloat("size", 5))
	contextFieldsStr := tcr.GetString("context_fields", "[]")

	// Validate context_fields is a JSON array.
	var contextFields []string
	if err := json.Unmarshal([]byte(contextFieldsStr), &contextFields); err != nil {
		return mcp.NewToolResultError("context_fields must be a JSON array: " + err.Error()), nil
	}
	if contextFields == nil {
		return mcp.NewToolResultError("context_fields must be a JSON array: null"), nil
	}

	body := map[string]any{
		"name":                    name,
		"type":                    "LLM_JUDGMENT",
		"querySetId":              querySetID,
		"searchConfigurationList": []string{searchConfigID},
		"modelId":                 modelID,
		"size":                    size,
		"contextFields":           contextFields,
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
	return mcp.NewToolResultText("LLM judgment list created:\n" + formatted), nil
}
