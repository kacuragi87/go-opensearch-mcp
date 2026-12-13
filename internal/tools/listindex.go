package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/kacuragi87/go-opensearch-mcp/internal/client"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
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

// toolListIndexHandler ports the Python list_indices_tool.
//
// Fanout: one cluster request per call, two on the 403 fallback path; the
// version probe adds one request on the first call of the process only
// (the client caches it).
func toolListIndexHandler(ctx context.Context, c *client.Client, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	// Version gate: min_version "1.0.0" from the Python TOOL_REGISTRY entry.
	// CheckVersion is fail-open; the call site exists so a later tool with a
	// real min_version has the pattern.
	if err := c.CheckVersion(ctx, client.Version{Major: 1, Minor: 0, Patch: 0}); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	index := tcr.GetString("index", "")
	includeDetail := tcr.GetBool("include_detail", true)

	switch {
	case !includeDetail:
		// Python's names-only branch discards is_fallback: bare names, no note,
		// even on the fallback path.
		names, _, err := listIndices(ctx, c, index)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		namesJSON, err := formatJSON(names)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText("Indices:\n" + namesJSON), nil

	case index != "":
		body, err := c.IndexDetail(ctx, index)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		return mcp.NewToolResultText("Index information for " + index + ":\n" + string(body)), nil

	default:
		body, isFallback, err := listIndicesRaw(ctx, c, index)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		text := "All indices information:\n" + string(body)
		if isFallback {
			text += "\nNote: insufficient permissions for _cat/indices (requires cluster_monitor and indices_monitor). Falling back to _resolve/index. Showing index names only — health, size, and doc count are unavailable."
		}
		return mcp.NewToolResultText(text), nil
	}
}

// Register wires the tools this build ships into the server. It is the single
// call site mcpserver.New uses, so a future tool-visibility policy has one
// obvious home and the tool list is one list to reason about.
func Register(s *server.MCPServer, c *client.Client) {
	s.AddTool(toolListIndex(), func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolListIndexHandler(ctx, c, tcr)
	})
}

// listIndices returns the index names for the names-only path: the cat response
// decoded to names, or the resolved names on the 403 fallback. The isFallback
// flag is discarded here (Python's names-only branch drops it); the detail path
// uses listIndicesRaw, which keeps it.
func listIndices(ctx context.Context, c *client.Client, index string) ([]string, bool, error) {
	body, isFallback, err := listIndicesRaw(ctx, c, index)
	if err != nil {
		return nil, isFallback, err
	}
	var elements []struct {
		Index string `json:"index"`
	}
	if err := json.Unmarshal(body, &elements); err != nil {
		return nil, isFallback, fmt.Errorf("decode _cat/indices response: %w", err)
	}
	names := make([]string, 0, len(elements))
	for _, el := range elements {
		names = append(names, el.Index)
	}
	return names, isFallback, nil
}

// listIndicesRaw ports the Python list_indices helper: GET
// /_cat/indices?format=json, scoped to an index pattern when one is given,
// and on a 403 a fallback to GET /_resolve/index/{pattern}.
//
// The 403 is recognized by the status on the client's typed error, not by
// its message text. The body returned is the JSON the output paths format —
// the raw cat body on success, the [{'index': name}...] array on fallback;
// isFallback tells the caller to append the note.
func listIndicesRaw(ctx context.Context, c *client.Client, index string) ([]byte, bool, error) {
	body, err := c.ListIndicesRaw(ctx, index)
	if err == nil {
		return body, false, nil
	}

	var typed *client.Error
	if !(errors.As(err, &typed) && typed != nil && typed.Status == http.StatusForbidden) {
		return nil, false, err
	}

	pattern := index
	if pattern == "" {
		pattern = "*"
	}
	resolved, err := c.ResolveIndex(ctx, pattern)
	if err != nil {
		return nil, true, err
	}

	type indexOnly struct {
		Index string `json:"index"`
	}
	list := make([]indexOnly, 0, len(resolved))
	for _, name := range resolved {
		list = append(list, indexOnly{Index: name})
	}
	out, err := formatJSON(list)
	if err != nil {
		return nil, true, fmt.Errorf("encode fallback index names: %w", err)
	}
	return []byte(out), true, nil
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
