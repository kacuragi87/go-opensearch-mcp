package indices

import (
	"context"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameGetIndexInfo = "GetIndexInfoTool"

// toolGetIndexInfo builds the tool definition. The schema mirrors the Python
// GetIndexInfoArgs: index (string, required, wildcards supported).
func toolGetIndexInfo() mcp.Tool {
	return mcp.NewTool(ToolNameGetIndexInfo,
		mcp.WithDescription("Gets detailed information about an index including mappings, settings, and aliases. Supports wildcards in index names."),
		mcp.WithString("index",
			mcp.Description("The name of the index to get detailed information for. Wildcards are supported."),
			mcp.Required(),
		),
	)
}

// toolGetIndexInfoHandler ports the Python get_index_info_tool. It reuses the
// existing client.IndexDetail (GET /{index}, raw body).
func toolGetIndexInfoHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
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

	body, err := c.IndexDetail(ctx, index)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	// Raw bytes are the cluster's compact JSON (see IndexMappingRaw).
	return mcp.NewToolResultText("Detailed information for index: " + index + ":\n" + string(body)), nil
}
