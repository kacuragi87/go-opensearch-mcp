package cluster

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/iancoleman/orderedmap"
	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameGetLongRunningTasks = "GetLongRunningTasksTool"

// toolGetLongRunningTasks builds the tool definition. The schema mirrors the
// Python GetLongRunningTasksArgs: limit (number, default 10).
func toolGetLongRunningTasks() mcp.Tool {
	return mcp.NewTool(ToolNameGetLongRunningTasks,
		mcp.WithDescription("Gets information about long-running tasks in the cluster, sorted by running time in descending order."),
		mcp.WithNumber("limit",
			mcp.Description("The maximum number of tasks to return. Default is 10."),
			mcp.DefaultNumber(10),
		),
	)
}

// toolGetLongRunningTasksHandler ports Python's get_long_running_tasks_tool.
// Columns come from the first row's keys (orderedmap); missing cells render as
// "N/A".
func toolGetLongRunningTasksHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 1, Minor: 0, Patch: 0}); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	// Python treats limit=None or limit=0 as "no truncation". mcp-go's GetInt
	// cannot distinguish absent from null, so read presence explicitly.
	limit := 10 // default
	if raw, ok := tcr.GetArguments()["limit"]; ok && raw != nil {
		limit = int(tcr.GetFloat("limit", 10))
	}

	body, err := c.CatTasksRaw(ctx)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	var rows []orderedmap.OrderedMap
	if err := json.Unmarshal(body, &rows); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	if len(rows) == 0 {
		return mcp.NewToolResultText("No tasks found in the cluster."), nil
	}

	// Python truncates only when limit is truthy (`if args.limit`): 0 and
	// negative do not truncate. The negative-slice bug is not ported.
	if limit > 0 && limit < len(rows) {
		rows = rows[:limit]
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

	message := "Top " + strconv.Itoa(len(rows)) + " long-running tasks sorted by running time"
	return mcp.NewToolResultText(message + ":\n" + format.PipeTable(cells, columns)), nil
}
