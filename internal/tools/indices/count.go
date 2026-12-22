package indices

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameCount = "CountTool"

// toolCount builds the tool definition. The schema mirrors the Python generated
// CountTool: an optional index and an optional body. The spec's query parameters
// are $ref entries the generator drops (extract_parameters skips parameters
// without an inline name), so none are exposed.
func toolCount() mcp.Tool {
	return mcp.NewTool(ToolNameCount,
		mcp.WithDescription("Returns number of documents matching a query."),
		mcp.WithString("index",
			mcp.Description("The name or pattern of the index to count documents in"),
		),
		mcp.WithAny("body",
			mcp.Description("Request body"),
		),
	)
}

// toolCountHandler ports the Python generated count tool. The response is
// returned bare — no message prefix — because Python's tool_generator returns
// json.dumps(response) with no prefix and this port mirrors that (spec §Response
// and errors). This is a deliberate divergence from the prefixed house style of
// the hand-written indices tools.
func toolCountHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 1, Minor: 0, Patch: 0}); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	raw, present := rawBodyField(tcr)
	body, err := jsonBody(raw, present)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	index := tcr.GetString("index", "")
	resp, err := c.CountRaw(ctx, index, body)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	return mcp.NewToolResultText(string(resp)), nil
}
