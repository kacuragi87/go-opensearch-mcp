package indices

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/kacuragi87/go-opensearch-mcp/internal/client"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const toolNameSearchIndex = "SearchIndexTool"

// defaultMaxSizeLimit mirrors the Python TOOL_REGISTRY default for
// SearchIndexTool; the config override (Task 6) replaces it when set.
const defaultMaxSizeLimit = 100

// toolSearchIndex builds the tool definition. The schema mirrors the Python
// SearchIndexArgs: index (string, required), query_dsl (any), format (string,
// default "json"), size (number, default 10).
func toolSearchIndex() mcp.Tool {
	return mcp.NewTool(toolNameSearchIndex,
		mcp.WithDescription("Searches an index using a query written in query domain-specific language (DSL) in OpenSearch. PREREQUISITE: You need to know the mappings of the index before constructing queries."),
		mcp.WithString("index",
			mcp.Description("The name of the index to search in"),
			mcp.Required(),
		),
		mcp.WithString("query_dsl",
			mcp.Description("The search query in OpenSearch query DSL format. For keyword-type fields (mapping shows \"type\": \"keyword\"), use field name DIRECTLY - do NOT add .keyword suffix. For text-type fields with .keyword subfields, use the .keyword suffix for exact matches. For date/time range queries, MUST include \"format\" parameter (commonly \"format\": \"strict_date_optional_time||epoch_millis\"), e.g. {\"range\": {\"timestamp\": {\"gte\": \"2025-12-29T17:15:12Z\", \"lte\": \"2025-12-30T08:15:12Z\", \"format\": \"strict_date_optional_time||epoch_millis\"}}}; if using non-ISO formats, adjust \"format\" accordingly."),
			mcp.Required(),
		),
		mcp.WithString("format",
			mcp.Description("Output format: \"json\" or \"csv\""),
			mcp.DefaultString("json"),
		),
		mcp.WithNumber("size",
			mcp.Description("Number of search results to return. The maximum allowed value is 100, unless overridden by configuration."),
			mcp.DefaultNumber(10),
		),
	)
}

// toolSearchIndexHandler ports the Python search_index_tool: validate the DSL,
// normalise scientific notation, clamp size, search, and render JSON or CSV.
// maxSizeLimit is the effective limit from the config chain (default 100).
func toolSearchIndexHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest, maxSizeLimit int) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	index := tcr.GetString("index", "")
	format := strings.ToLower(tcr.GetString("format", "json"))
	size := int(tcr.GetFloat("size", 10))

	queryRaw, err := queryDSLBytes(tcr)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	normalized, err := normalizeScientificNotation(queryRaw)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	body, err := searchIndexBody(normalized, size, maxSizeLimit)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	resp, err := c.SearchRaw(ctx, index, body)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	if format == "csv" {
		var result any
		if err := json.Unmarshal(resp, &result); err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText("Search results from " + index + " (CSV format):\n" + hitsToCSV(result)), nil
	}

	return mcp.NewToolResultText("Search results from " + index + " (JSON format):\n" + string(resp)), nil
}

// queryDSLBytes extracts query_dsl from the request arguments. The argument is
// either a JSON string (validated first, Python validate_json_string) or an
// object (marshalled back to JSON). GetString alone would silently drop the
// object form, so the raw argument map is read directly.
func queryDSLBytes(tcr mcp.CallToolRequest) (json.RawMessage, error) {
	args := tcr.GetArguments()
	v, ok := args["query_dsl"]
	if !ok {
		return nil, &jsonSyntaxError{msg: "missing query_dsl", line: 0, col: 0}
	}
	switch q := v.(type) {
	case string:
		if err := validateJSONString(q); err != nil {
			return nil, err
		}
		return json.RawMessage(q), nil
	default:
		out, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		return out, nil
	}
}

// searchIndexBody sets the size on the query body and clamps it to maxLimit,
// mirroring Python's effective_size = min(args.size, max_size_limit).
func searchIndexBody(query json.RawMessage, size, maxLimit int) ([]byte, error) {
	var m map[string]any
	dec := json.NewDecoder(strings.NewReader(string(query)))
	dec.UseNumber()
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	effective := size
	if effective > maxLimit {
		effective = maxLimit
	}
	m["size"] = effective
	return json.Marshal(m)
}