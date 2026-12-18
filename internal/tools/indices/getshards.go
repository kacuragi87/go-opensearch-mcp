package indices

import (
	"context"
	"encoding/json"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameGetShards = "GetShardsTool"

// shardColumns is the fixed pipe-table header from the Python get_shards_tool.
var shardColumns = []string{"index", "shard", "prirep", "state", "docs", "store", "ip", "node"}

// toolGetShards builds the tool definition. The schema mirrors the Python
// GetShardsArgs: index (string, required).
func toolGetShards() mcp.Tool {
	return mcp.NewTool(ToolNameGetShards,
		mcp.WithDescription("Gets information about shards in OpenSearch"),
		mcp.WithString("index",
			mcp.Description("The name of the index to get shard information for"),
			mcp.Required(),
		),
	)
}

// toolGetShardsHandler ports the Python get_shards_tool: the output is the
// pipe table only, no message prefix. Missing keys render as empty strings
// (maintainer ruling: no invented error paths for unreachable KeyError).
func toolGetShardsHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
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

	body, err := c.CatShardsRaw(ctx, index)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	var rows []map[string]any
	if err := json.Unmarshal(body, &rows); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	cells := make([][]string, len(rows))
	for i, row := range rows {
		cells[i] = make([]string, len(shardColumns))
		for j, col := range shardColumns {
			cells[i][j] = format.CatCell(row[col], "")
		}
	}
	return mcp.NewToolResultText(format.PipeTable(cells, shardColumns)), nil
}
