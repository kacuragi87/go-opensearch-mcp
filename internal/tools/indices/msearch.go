package indices

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameMsearch = "MsearchTool"

// msearchBodyDescription is the generator's BODY_DESCRIPTIONS['msearch'] string
// (tool_generator.py:23), verbatim.
const msearchBodyDescription = "Request body as NDJSON format: alternating lines of header and query objects ending with \\n. Alternatively, pass a JSON array [header, query, header, query, ...] and the tool will convert it to NDJSON for you."

// toolMsearch builds the tool definition. The schema mirrors the Python
// generated MsearchTool: an optional index and a required body.
func toolMsearch() mcp.Tool {
	return mcp.NewTool(ToolNameMsearch,
		mcp.WithDescription("Allows to execute several search operations in one request."),
		mcp.WithString("index",
			mcp.Description("The name or pattern of the index to run the searches against"),
		),
		mcp.WithAny("body",
			mcp.Description(msearchBodyDescription),
			mcp.Required(),
		),
	)
}

// toolMsearchHandler ports the Python generated msearch tool. The body is
// converted to NDJSON (ndjsonBody); the response is returned bare (spec
// §Response and errors), like the other generated tools.
func toolMsearchHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 1, Minor: 0, Patch: 0}); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	raw, present := rawBodyField(tcr)
	if !present {
		return mcp.NewToolResultError("'body' field is required: the request body"), nil
	}
	body, err := ndjsonBody(raw, true)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	index := tcr.GetString("index", "")
	resp, err := c.MsearchRaw(ctx, index, body)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	return mcp.NewToolResultText(string(resp)), nil
}
