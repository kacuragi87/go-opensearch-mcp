package core

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameGenericOpenSearchAPI = "GenericOpenSearchApiTool"

// toolGenericOpenSearchAPI builds the tool definition. The schema mirrors the
// Python GenericOpenSearchApiArgs: path (string, required), method (string,
// default "GET"), query_params (object), body (any), headers (object).
func toolGenericOpenSearchAPI() mcp.Tool {
	return mcp.NewTool(ToolNameGenericOpenSearchAPI,
		mcp.WithDescription("A flexible tool for calling any OpenSearch API endpoint. Supports all HTTP methods with custom paths, query parameters, request bodies, and headers. Use this when you need to access OpenSearch APIs that don't have dedicated tools, or when you need more control over the request. Leverages your knowledge of OpenSearch API documentation to construct appropriate requests."),
		mcp.WithString("path",
			mcp.Description("The API endpoint path (e.g., \"/_search\", \"/_cat/indices\", \"/my_index/_doc/1\"). Should start with \"/\"."),
			mcp.Required(),
		),
		mcp.WithString("method",
			mcp.Description("HTTP method to use (GET, POST, PUT, DELETE, HEAD, PATCH)"),
			mcp.DefaultString("GET"),
		),
		mcp.WithObject("query_params",
			mcp.Description("Query parameters to include in the request URL as key-value pairs"),
		),
		mcp.WithAny("body",
			mcp.Description("Request body for GET/POST/PUT requests. Can be a JSON object, string, or None"),
		),
		mcp.WithObject("headers",
			mcp.Description("Additional HTTP headers to include in the request"),
		),
	)
}

// toolGenericOpenSearchAPIHandler ports Python's generic_opensearch_api_tool.
// The handler is unchanged and method-agnostic: the write-method gate
// (allow_write) lives in the constructor wrapper (see NewGenericOpenSearchAPI
// in constructors.go), so a blocked call never reaches this function.
func toolGenericOpenSearchAPIHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 1, Minor: 0, Patch: 0}); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	method := strings.ToUpper(tcr.GetString("method", "GET"))
	switch method {
	case "GET", "POST", "PUT", "DELETE", "HEAD", "PATCH":
	default:
		return mcp.NewToolResultError(fmt.Sprintf("Invalid HTTP method %q. Valid methods are: GET, POST, PUT, DELETE, HEAD, PATCH", method)), nil
	}

	path, err := tcr.RequireString("path")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	if !strings.HasPrefix(path, "/") {
		return mcp.NewToolResultError("API path must start with \"/\""), nil
	}

	query, queryParams, err := queryParams(tcr)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	body, err := bodyBytes(tcr)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	headers, err := headersMap(tcr)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	resp, err := c.GenericAPIRaw(ctx, method, path, query, body, headers)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	message := fmt.Sprintf("OpenSearch API Response (%s %s)", method, path)
	if len(query) > 0 {
		message += " with query params: " + formatQueryParams(queryParams)
	}
	return mcp.NewToolResultText(message + ":\n" + string(resp)), nil
}

// formatQueryParams renders the decoded query_params map for the message in a
// deterministic key order — Go map iteration is random, so the same request
// would render differently from run to run. Values print through formatParamValue
// so json.Number keeps its literal form.
func formatQueryParams(params map[string]any) string {
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var b strings.Builder
	b.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(k)
		b.WriteByte(':')
		b.WriteString(formatParamValue(params[k]))
	}
	b.WriteByte('}')
	return b.String()
}

// queryParams decodes query_params into url.Values plus the decoded map for
// the message. The raw envelope is decoded into json.RawMessage per value so
// every scalar reaches the wire: strings and bools like Python's urlencode
// accepts, and numbers keep their literal form (the bodyBytes pattern) — the
// wire delivers every JSON number as float64, and fmt.Sprint(float64) would
// exponent-encode 1000000 as 1e+06 and round the epoch-millis value.
// json.Number renders exactly. The message shows the decoded map itself
// (Python f-string on the dict), not the url.Values slice form.
func queryParams(tcr mcp.CallToolRequest) (url.Values, map[string]any, error) {
	if raw, ok := tcr.GetRawArguments().(json.RawMessage); ok && len(raw) > 0 {
		var env map[string]json.RawMessage
		if err := json.Unmarshal(raw, &env); err != nil {
			return nil, nil, err
		}
		q, ok := env["query_params"]
		if !ok || len(q) == 0 || string(q) == "null" {
			return nil, nil, nil
		}
		var m map[string]json.RawMessage
		if err := json.Unmarshal(q, &m); err != nil {
			return nil, nil, err
		}
		out := url.Values{}
		values := make(map[string]any, len(m))
		for k, b := range m {
			if len(b) > 0 && b[0] == '"' {
				var s string
				if err := json.Unmarshal(b, &s); err != nil {
					return nil, nil, err
				}
				out[k] = []string{s}
				values[k] = s
				continue
			}
			switch string(b) {
			case "true":
				out[k] = []string{"true"}
				values[k] = true
				continue
			case "false":
				out[k] = []string{"false"}
				values[k] = false
				continue
			}
			// json.Unmarshal(b, &n) accepts null without error (n == ""),
			// so reject null before the number branch — same error as
			// objects/arrays, not an empty-string param (?k= on the wire).
			var n json.Number
			if string(b) == "null" {
				return nil, nil, fmt.Errorf("query_params value for %q must be a string, number, or boolean", k)
			}
			if err := json.Unmarshal(b, &n); err == nil {
				out[k] = []string{n.String()}
				values[k] = n
				continue
			}
			return nil, nil, fmt.Errorf("query_params value for %q must be a string, number, or boolean", k)
		}
		return out, values, nil
	}

	args := tcr.GetArguments()
	v, ok := args["query_params"]
	if !ok || v == nil {
		return nil, nil, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, nil, fmt.Errorf("query_params must be an object")
	}
	out := url.Values{}
	values := make(map[string]any, len(m))
	for k, val := range m {
		out[k] = []string{formatParamValue(val)}
		values[k] = val
	}
	return out, values, nil
}

// formatParamValue renders one query_params value for the wire: json.Number
// keeps its literal form, everything else renders through fmt.Sprint.
func formatParamValue(val any) string {
	if n, ok := val.(json.Number); ok {
		return n.String()
	}
	return fmt.Sprint(val)
}

// bodyBytes extracts body from the arguments. The raw envelope is preferred
// (the querybody.go pattern): mcp-go decodes Arguments with plain
// json.Unmarshal, so a map round-trip turns integers above 2^53 into float64;
// GetRawArguments preserves the exact bytes. A string body is sent verbatim;
// an object body is re-encoded byte-exactly.
func bodyBytes(tcr mcp.CallToolRequest) ([]byte, error) {
	if raw, ok := tcr.GetRawArguments().(json.RawMessage); ok && len(raw) > 0 {
		var env map[string]json.RawMessage
		if err := json.Unmarshal(raw, &env); err != nil {
			return nil, err
		}
		b, ok := env["body"]
		if !ok || len(b) == 0 || string(b) == "null" {
			return nil, nil
		}
		if len(b) > 0 && b[0] == '"' {
			var s string
			if err := json.Unmarshal(b, &s); err != nil {
				return nil, err
			}
			return []byte(s), nil
		}
		return b, nil
	}

	args := tcr.GetArguments()
	v, ok := args["body"]
	if !ok || v == nil {
		return nil, nil
	}
	switch b := v.(type) {
	case string:
		return []byte(b), nil
	default:
		out, err := json.Marshal(b)
		if err != nil {
			return nil, err
		}
		return out, nil
	}
}

// headersMap decodes headers into the map the wrapper sends.
func headersMap(tcr mcp.CallToolRequest) (map[string]string, error) {
	args := tcr.GetArguments()
	v, ok := args["headers"]
	if !ok || v == nil {
		return nil, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("headers must be an object")
	}
	out := make(map[string]string, len(m))
	for k, val := range m {
		s, ok := val.(string)
		if !ok {
			return nil, fmt.Errorf("header %q must be a string", k)
		}
		out[k] = s
	}
	return out, nil
}
