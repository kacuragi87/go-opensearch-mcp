package indices

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const toolNameGetShards = "GetShardsTool"

// shardColumns is the fixed pipe-table header from the Python get_shards_tool.
var shardColumns = []string{"index", "shard", "prirep", "state", "docs", "store", "ip", "node"}

// toolGetShards builds the tool definition. The schema mirrors the Python
// GetShardsArgs: index (string, required).
func toolGetShards() mcp.Tool {
	return mcp.NewTool(toolNameGetShards,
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
		return mcp.NewToolResultError(err.Error()), nil
	}

	index, idxErr := requireIndex(tcr)
	if idxErr != nil {
		return idxErr, nil
	}

	body, err := c.CatShardsRaw(ctx, index)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	var rows []map[string]any
	if err := json.Unmarshal(body, &rows); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	cells := make([][]string, len(rows))
	for i, row := range rows {
		cells[i] = make([]string, len(shardColumns))
		for j, col := range shardColumns {
			cells[i][j] = catCell(row[col], "")
		}
	}
	return mcp.NewToolResultText(pipeTable(cells, shardColumns)), nil
}

// catCell renders one cat JSON value as a table cell. Numbers are formatted
// without exponent or trailing-zero noise (Python str() on the decoded value).
func catCell(v any, missing string) string {
	if v == nil {
		return missing
	}
	switch n := v.(type) {
	case string:
		return n
	case float64:
		return strconv.FormatFloat(n, 'f', -1, 64)
	case json.Number:
		return n.String()
	default:
		return missing
	}
}

// pipeTable renders rows as a pipe-separated table: header line, then one line
// per row. Values are already stringified by the caller.
func pipeTable(cells [][]string, columns []string) string {
	var b strings.Builder
	b.WriteString(strings.Join(columns, " | ") + "\n")
	for _, row := range cells {
		b.WriteString(strings.Join(row, " | ") + "\n")
	}
	return b.String()
}
