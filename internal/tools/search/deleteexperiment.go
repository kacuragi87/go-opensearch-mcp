package search

import (
	"context"
	"encoding/json"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameDeleteExperiment = "DeleteExperimentTool"

// toolDeleteExperiment builds the tool definition. The Python DeleteExperimentArgs
// has one parameter: experiment_id (string, required).
func toolDeleteExperiment() mcp.Tool {
	return mcp.NewTool(ToolNameDeleteExperiment,
		mcp.WithDescription("Deletes an experiment by ID from the OpenSearch Search Relevance plugin."),
		mcp.WithString("experiment_id",
			mcp.Description("ID of the experiment to delete"),
			mcp.Required(),
		),
	)
}

// toolDeleteExperimentHandler ports Python's delete_experiment_tool.
func toolDeleteExperimentHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 3, Minor: 1, Patch: 0}); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	id, err := tcr.RequireString("experiment_id")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	body, err := c.DeleteExperiment(ctx, id)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	formatted, err := format.FormatJSON(json.RawMessage(body))
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	return mcp.NewToolResultText("Experiment " + id + " deleted:\n" + formatted), nil
}
