package indices

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/kacuragi87/go-opensearch-mcp/internal/opensearch"
	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

const toolNameListIndex = "ListIndexTool"

// toolListIndex builds the tool definition. The schema mirrors the Python
// ListIndicesArgs: index (string, default "") and include_detail (boolean,
// default true), neither required.
func toolListIndex() mcp.Tool {
	return mcp.NewTool(toolNameListIndex,
		mcp.WithDescription("Lists indices in the OpenSearch cluster. If an index name or pattern is specified, return only information about the provided index or index pattern. The include_detail flag controls output: if False, returns only index name(s); if True (default), returns full metadata."),
		mcp.WithString("index",
			mcp.Description("The name of the index or index pattern to get information for."),
			mcp.DefaultString(""),
		),
		mcp.WithBoolean("include_detail",
			mcp.Description("Whether to include detailed information. If False, returns only index name(s). If True, returns full metadata."),
			mcp.DefaultBool(true),
		),
	)
}

// listIndexFallbackNote is the Python list_indices_tool fallback_note
// verbatim, leading newline included. Appended only on the include_detail=true
// no-index fallback path: the names-only branch discards is_fallback, so a
// fallback there returns bare names and no note.
const listIndexFallbackNote = "\nNote: insufficient permissions for _cat/indices (requires cluster_monitor and indices_monitor). Falling back to _resolve/index. Showing index names only — health, size, and doc count are unavailable."

// toolListIndexHandler ports the Python list_indices_tool.
//
// Fanout: one cluster request per call, two on the 403 fallback path; the
// version probe adds one request on the first call of the process only
// (the client caches it).
func toolListIndexHandler(ctx context.Context, deps Deps, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if deps.Client == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	// Version gate: min_version "1.0.0" from the Python TOOL_REGISTRY entry.
	// CheckVersion is fail-open; the call site exists so a later tool with a
	// real min_version has the pattern.
	if err := deps.Client.CheckVersion(ctx, opensearch.Version{Major: 1, Minor: 0, Patch: 0}); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	index := tcr.GetString("index", "")
	includeDetail := tcr.GetBool("include_detail", true)

	switch {
	case !includeDetail:
		body, _, err := listIndices(ctx, deps.Client, index)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		names, err := extractIndexNames(body)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		namesJSON, err := formatJSON(names)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText("Indices:\n" + namesJSON), nil

	case index != "":
		resp, err := deps.Client.Do(ctx, opensearch.Request{
			Method: http.MethodGet,
			Path:   "/" + index,
		})
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText("Index information for " + index + ":\n" + string(resp.Body)), nil

	default:
		body, isFallback, err := listIndices(ctx, deps.Client, index)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		text := "All indices information:\n" + string(body)
		if isFallback {
			text += listIndexFallbackNote
		}
		return mcp.NewToolResultText(text), nil
	}
}

// registerToolListIndex wires the tool into the server.
func registerToolListIndex(s *mcpgo.MCPServer, deps Deps) {
	s.AddTool(toolListIndex(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolListIndexHandler(ctx, deps, tcr)
	})
}

// listIndices ports the Python list_indices helper: GET
// /_cat/indices?format=json, scoped to an index pattern when one is given,
// and on a 403 a fallback to GET /_resolve/index/{pattern}.
//
// The 403 is recognized by the status on the client's typed error, not by
// its message text. The body returned is the JSON array the output paths
// format; isFallback tells the caller to append the note.
func listIndices(ctx context.Context, client *opensearch.Client, index string) ([]byte, bool, error) {
	req := opensearch.Request{
		Method: http.MethodGet,
		Path:   "/_cat/indices",
		Params: url.Values{"format": []string{"json"}},
	}
	if index != "" {
		req.Path += "/" + index
	}
	resp, err := client.Do(ctx, req)
	if err == nil {
		return resp.Body, false, nil
	}

	var typed *opensearch.Error
	if !(errors.As(err, &typed) && typed != nil && typed.Status == http.StatusForbidden) {
		return nil, false, err
	}

	pattern := index
	if pattern == "" {
		pattern = "*"
	}
	resolveResp, err := client.Do(ctx, opensearch.Request{
		Method: http.MethodGet,
		Path:   "/_resolve/index/" + pattern,
	})
	if err != nil {
		return nil, true, err
	}

	var resolved struct {
		Indices []struct {
			Name string `json:"name"`
		} `json:"indices"`
	}
	if err := json.Unmarshal(resolveResp.Body, &resolved); err != nil {
		return nil, true, fmt.Errorf("decode _resolve/index response: %w", err)
	}

	type indexOnly struct {
		Index string `json:"index"`
	}
	names := make([]indexOnly, 0, len(resolved.Indices))
	for _, idx := range resolved.Indices {
		names = append(names, indexOnly{Index: idx.Name})
	}
	body, err := formatJSON(names)
	if err != nil {
		return nil, true, fmt.Errorf("encode fallback index names: %w", err)
	}
	return []byte(body), true, nil
}

// extractIndexNames picks the "index" field of every element of a
// _cat/indices?format=json body that is a JSON object carrying one — the Go
// form of Python's
// [item.get('index') for item in indices if isinstance(item, dict) and 'index' in item].
func extractIndexNames(body []byte) ([]json.RawMessage, error) {
	var elements []json.RawMessage
	if err := json.Unmarshal(body, &elements); err != nil {
		return nil, fmt.Errorf("decode _cat/indices response: %w", err)
	}
	names := make([]json.RawMessage, 0, len(elements))
	for _, el := range elements {
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(el, &fields); err != nil {
			continue // not an object: the isinstance check skips it
		}
		if raw, ok := fields["index"]; ok {
			names = append(names, raw)
		}
	}
	return names, nil
}

// formatJSON renders v the way Python's format_json does:
// json.dumps(v, separators=(',', ':'), ensure_ascii=False) — compact, and
// the characters Go would HTML-escape by default preserved.
func formatJSON(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return string(bytes.TrimSuffix(buf.Bytes(), []byte("\n"))), nil
}
