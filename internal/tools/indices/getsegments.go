package indices

import (
	"context"
	"encoding/json"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameGetSegments = "GetSegmentsTool"

// segmentColumns is the fixed pipe-table header from the Python
// get_segments_tool.
var segmentColumns = []string{
	"index", "shard", "prirep", "segment", "generation",
	"docs.count", "docs.deleted", "size",
	"memory.bookkeeping", "memory.vectors", "memory.docvalues", "memory.terms",
	"version",
}

// toolGetSegments builds the tool definition. The schema mirrors the Python
// GetSegmentsArgs: index (string, optional).
func toolGetSegments() mcp.Tool {
	return mcp.NewTool(ToolNameGetSegments,
		mcp.WithDescription("Gets information about Lucene segments in indices, including memory usage, document counts, and segment sizes. Can be filtered by specific indices."),
		mcp.WithString("index",
			mcp.Description("Limit the information returned to the specified indices. If not provided, returns segments for all indices."),
		),
	)
}

// toolGetSegmentsHandler ports the Python get_segments_tool: message line,
// then the pipe table. Missing keys render as "N/A" (Python .get(key, "N/A")).
func toolGetSegmentsHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 1, Minor: 0, Patch: 0}); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	index := tcr.GetString("index", "")

	body, err := c.CatSegmentsRaw(ctx, index)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	var rows []map[string]any
	if err := json.Unmarshal(body, &rows); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	cells := make([][]string, len(rows))
	for i, row := range rows {
		cells[i] = make([]string, len(segmentColumns))
		for j, col := range segmentColumns {
			cells[i][j] = format.CatCell(row[col], "N/A")
		}
	}

	message := "Segment information for all indices"
	if index != "" {
		message = "Segment information for index: " + index
	}
	return mcp.NewToolResultText(message + ":\n" + format.PipeTable(cells, segmentColumns)), nil
}
