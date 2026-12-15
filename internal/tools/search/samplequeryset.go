package search

import (
	"context"
	"encoding/json"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameSampleQuerySet = "SampleQuerySetTool"

// toolSampleQuerySet builds the tool definition. The Python SampleQuerySetArgs
// has: name (string, required), query_set_size (int, default 20),
// sampling (string, default "topn"), description (string, optional).
func toolSampleQuerySet() mcp.Tool {
	return mcp.NewTool(ToolNameSampleQuerySet,
		mcp.WithDescription("Creates a query set by sampling top queries from user behavior data (UBI)."),
		mcp.WithString("name",
			mcp.Description("Name of the query set"),
			mcp.Required(),
		),
		mcp.WithNumber("query_set_size",
			mcp.Description("Number of top queries to sample (default: 20)"),
			mcp.DefaultNumber(20),
		),
		mcp.WithString("sampling",
			mcp.Description("Sampling method: \"topn\" (most frequent N queries), \"random\" (random sample), \"pptss\" (probability-proportional-to-size sampling), \"all\" (all queries)"),
			mcp.DefaultString("topn"),
		),
		mcp.WithString("description",
			mcp.Description("Optional description of the query set"),
		),
	)
}

// toolSampleQuerySetHandler ports Python's sample_query_set_tool.
func toolSampleQuerySetHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 3, Minor: 1, Patch: 0}); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	name, err := tcr.RequireString("name")
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	size := int(tcr.GetFloat("query_set_size", 20))
	sampling := tcr.GetString("sampling", "topn")
	description := tcr.GetString("description", "")

	desc := description
	if desc == "" {
		desc = "Query set: " + name + " (" + sampling + ", size=" + itoa(size) + ")"
	}
	body := map[string]any{
		"name":         name,
		"description":  desc,
		"sampling":     sampling,
		"querySetSize": size,
	}
	bodyJSON, err := json.Marshal(body)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	resp, err := c.SampleQuerySet(ctx, bodyJSON)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	formatted, err := format.FormatJSON(json.RawMessage(resp))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return mcp.NewToolResultText("Query set sampled:\n" + formatted), nil
}

// itoa is a small helper to avoid importing strconv for one call.
func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var buf [20]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	return string(buf[pos:])
}
