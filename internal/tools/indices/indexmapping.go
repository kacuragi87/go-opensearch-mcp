package indices

import (
	"context"

	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameIndexMapping = "IndexMappingTool"

// toolIndexMapping builds the tool definition. The schema mirrors the Python
// GetIndexMappingArgs: index (string, required).
func toolIndexMapping() mcp.Tool {
	return mcp.NewTool(ToolNameIndexMapping,
		mcp.WithDescription("Retrieves index mapping and setting information for an index in OpenSearch"),
		mcp.WithString("index",
			mcp.Description("The name of the index to get mapping information for"),
			mcp.Required(),
		),
	)
}

// toolIndexMappingHandler ports the Python get_index_mapping_tool. No version
// gate: the Python TOOL_REGISTRY entry for IndexMappingTool has no min_version.
func toolIndexMappingHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	index, idxErr := requireIndex(tcr)
	if idxErr != nil {
		return idxErr, nil
	}

	body, err := c.IndexMappingRaw(ctx, index)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	// The raw bytes are the cluster's compact JSON; Python's format_json(dict)
	// re-dumps the parsed dict compactly, which for an already-compact cluster
	// reply is the same bytes. Re-encoding through Go's encoder would reorder
	// map keys, so the raw body is returned verbatim.
	return mcp.NewToolResultText("Mapping for " + index + ":\n" + string(body)), nil
}
