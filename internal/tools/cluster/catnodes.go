package cluster

import (
	"context"
	"encoding/json"

	"github.com/iancoleman/orderedmap"
	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameCatNodes = "CatNodesTool"

// toolCatNodes builds the tool definition. The schema mirrors the Python
// CatNodesArgs: metrics (string, optional).
func toolCatNodes() mcp.Tool {
	return mcp.NewTool(ToolNameCatNodes,
		mcp.WithDescription("Lists node-level information, including node roles and load metrics. Gets information about nodes metrics in the OpenSearch cluster, including system metrics pid, name, cluster_manager, ip, port, version, build, jdk, along with disk, heap, ram, and file_desc. Can be filtered to specific metrics."),
		mcp.WithString("metrics",
			mcp.Description("A comma-separated list of metrics to display. Available metrics include: id, name, ip, port, role, master, heap.percent, ram.percent, cpu, load_1m, load_5m, load_15m, disk.total, disk.used, disk.avail, disk.used_percent"),
		),
	)
}

// toolCatNodesHandler ports Python's cat_nodes_tool. Columns come from the
// first row's keys in cluster order (orderedmap preserves them); missing cells
// render as "N/A" (Python .get(col, 'N/A')).
func toolCatNodesHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 1, Minor: 0, Patch: 0}); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	metrics := tcr.GetString("metrics", "")

	body, err := c.CatNodesRaw(ctx, metrics)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	var rows []orderedmap.OrderedMap
	if err := json.Unmarshal(body, &rows); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	if len(rows) == 0 {
		return mcp.NewToolResultText("No nodes found in the cluster."), nil
	}

	columns := rows[0].Keys()
	cells := make([][]string, len(rows))
	for i, row := range rows {
		cells[i] = make([]string, len(columns))
		for j, col := range columns {
			v, ok := row.Get(col)
			if !ok {
				cells[i][j] = "N/A"
			} else {
				cells[i][j] = format.CatCell(v, "N/A")
			}
		}
	}

	message := "Node information for the cluster"
	if metrics != "" {
		message += " (metrics: " + metrics + ")"
	}
	return mcp.NewToolResultText(message + ":\n" + format.PipeTable(cells, columns)), nil
}
