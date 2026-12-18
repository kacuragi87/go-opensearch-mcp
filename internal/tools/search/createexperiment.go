package search

import (
	"context"
	"encoding/json"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameCreateExperiment = "CreateExperimentTool"

// toolCreateExperiment builds the tool definition. The Python CreateExperimentArgs
// has: query_set_id (string, required), search_configuration_ids (string, required — JSON array),
// experiment_type (string, required — enum), size (int, default 10),
// judgment_list_ids (string, optional — JSON array).
func toolCreateExperiment() mcp.Tool {
	return mcp.NewTool(ToolNameCreateExperiment,
		mcp.WithDescription("Creates a search relevance experiment using the OpenSearch Search Relevance plugin. Supports three experiment types: PAIRWISE_COMPARISON (compares 2 search configurations head-to-head), POINTWISE_EVALUATION (evaluates 1 configuration against judgment lists), HYBRID_OPTIMIZER (optimizes 1 configuration using judgment lists)."),
		mcp.WithString("query_set_id",
			mcp.Description("ID of the query set to use for the experiment"),
			mcp.Required(),
		),
		mcp.WithString("search_configuration_ids",
			mcp.Description("JSON array of search configuration IDs. PAIRWISE_COMPARISON requires exactly 2, POINTWISE_EVALUATION and HYBRID_OPTIMIZER require exactly 1. Example: [\"config-id-1\", \"config-id-2\"]"),
			mcp.Required(),
		),
		mcp.WithString("experiment_type",
			mcp.Description("Type of experiment: \"PAIRWISE_COMPARISON\" (compares 2 search configurations, no judgment lists required), \"POINTWISE_EVALUATION\" (evaluates 1 configuration against judgment lists), \"HYBRID_OPTIMIZER\" (optimizes 1 configuration using judgment lists)"),
			mcp.Required(),
		),
		mcp.WithNumber("size",
			mcp.Description("Number of results to retrieve per query (default: 10)"),
			mcp.DefaultNumber(10),
			mcp.Min(1),
		),
		mcp.WithString("judgment_list_ids",
			mcp.Description("JSON array of judgment list IDs. Required for POINTWISE_EVALUATION and HYBRID_OPTIMIZER. Example: [\"judgment-id-1\"] or [\"judgment-id-1\", \"judgment-id-2\"]"),
		),
	)
}

// toolCreateExperimentHandler ports Python's create_experiment_tool.
func toolCreateExperimentHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 3, Minor: 1, Patch: 0}); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	querySetID, err := tcr.RequireString("query_set_id")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	configIDsStr, err := tcr.RequireString("search_configuration_ids")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	experimentType, err := tcr.RequireString("experiment_type")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	size := int(tcr.GetFloat("size", 10))
	judgmentListIDsStr := tcr.GetString("judgment_list_ids", "")

	// Validate search_configuration_ids is a JSON array.
	var configIDs []string
	if err := json.Unmarshal([]byte(configIDsStr), &configIDs); err != nil {
		return mcp.NewToolResultError("search_configuration_ids must be a JSON array: " + err.Error()), nil
	}

	// Validate config counts per experiment type.
	var judgmentIDs []string
	switch experimentType {
	case "PAIRWISE_COMPARISON":
		if len(configIDs) != 2 {
			return mcp.NewToolResultError("PAIRWISE_COMPARISON requires exactly 2 search configuration IDs"), nil
		}
	case "POINTWISE_EVALUATION", "HYBRID_OPTIMIZER":
		if len(configIDs) != 1 {
			return mcp.NewToolResultError(experimentType + " requires exactly 1 search configuration ID"), nil
		}
		// Validate judgment_list_ids is required and non-empty.
		if judgmentListIDsStr == "" {
			return mcp.NewToolResultError(experimentType + " requires judgment_list_ids. Provide one or more judgment list IDs as a JSON array, e.g. [\"judgment-id-1\"] or [\"judgment-id-1\", \"judgment-id-2\"]"), nil
		}
		if err := json.Unmarshal([]byte(judgmentListIDsStr), &judgmentIDs); err != nil {
			return mcp.NewToolResultError("judgment_list_ids must be a non-empty JSON array: " + err.Error()), nil
		}
		if len(judgmentIDs) == 0 {
			return mcp.NewToolResultError("judgment_list_ids must be a non-empty JSON array"), nil
		}
	default:
		return mcp.NewToolResultError("invalid experiment_type: " + experimentType), nil
	}

	body := map[string]any{
		"querySetId":              querySetID,
		"searchConfigurationList": configIDs,
		"size":                    size,
		"type":                    experimentType,
	}

	// Add judgmentList for POINTWISE/HYBRID.
	if experimentType == "POINTWISE_EVALUATION" || experimentType == "HYBRID_OPTIMIZER" {
		body["judgmentList"] = judgmentIDs
	}

	bodyJSON, err := json.Marshal(body)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	resp, err := c.CreateExperiment(ctx, bodyJSON)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	formatted, err := format.FormatJSON(json.RawMessage(resp))
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	return mcp.NewToolResultText("Experiment created:\n" + formatted), nil
}
