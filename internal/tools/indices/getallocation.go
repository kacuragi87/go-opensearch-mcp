package indices

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/iancoleman/orderedmap"
	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameGetAllocation = "GetAllocationTool"

// toolGetAllocation builds the tool definition. The Python GetAllocationArgs
// has no parameters.
func toolGetAllocation() mcp.Tool {
	return mcp.NewTool(ToolNameGetAllocation,
		mcp.WithDescription("Gets information about shard allocation across nodes in the cluster from the /_cat/allocation endpoint."),
	)
}

// toolGetAllocationHandler ports the Python get_allocation_tool. Columns come
// from the first row's keys in cluster order (orderedmap preserves them);
// missing cells render as "N/A" (Python .get(col, 'N/A')).
func toolGetAllocationHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 1, Minor: 0, Patch: 0}); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	body, err := c.CatAllocationRaw(ctx)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	var rows []orderedmap.OrderedMap
	if err := json.Unmarshal(body, &rows); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	if len(rows) == 0 {
		return mcp.NewToolResultText("No allocation information found in the cluster."), nil
	}

	columns := rows[0].Keys()
	var b strings.Builder
	b.WriteString("Allocation information from /_cat/allocation endpoint:\n")
	b.WriteString(strings.Join(columns, " | ") + "\n")
	for _, row := range rows {
		cells := make([]string, len(columns))
		for j, col := range columns {
			v, ok := row.Get(col)
			if !ok {
				cells[j] = "N/A"
			} else {
				cells[j] = format.CatCell(v, "N/A")
			}
		}
		b.WriteString(strings.Join(cells, " | ") + "\n")
	}
	return mcp.NewToolResultText(b.String()), nil
}
