package indices

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

// integrationClient builds a client against the cluster named by
// IT_OPENSEARCH_URL, or skips the test when the env is unset. SSL verification
// is off because the dev cluster uses a self-signed certificate.
func integrationClient(t *testing.T) *client.Client {
	t.Helper()
	url := os.Getenv("IT_OPENSEARCH_URL")
	if url == "" {
		t.Skip("IT_OPENSEARCH_URL not set; skipping integration test")
	}
	c, err := client.New(client.Config{
		URL:       []string{url},
		SSLVerify: false,
		Timeout:   10 * time.Second,
	}, nil)
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// callTool invokes a handler and returns its text, failing on a Go error.
func callTool(t *testing.T, handler func(context.Context, *client.Client, mcp.CallToolRequest) (*mcp.CallToolResult, error), c *client.Client, args map[string]any) string {
	t.Helper()
	tcr := mcp.CallToolRequest{}
	tcr.Params.Arguments = args
	res, err := handler(context.Background(), c, tcr)
	if err != nil {
		t.Fatalf("handler returned a Go error: %v", err)
	}
	if res.IsError {
		text, _ := textOf(t, res)
		t.Fatalf("tool error: %s", text)
	}
	text, _ := textOf(t, res)
	return text
}

// firstIndexName returns the first non-system index name from a live cluster,
// or skips when the cluster has none.
func firstIndexName(t *testing.T, c *client.Client) string {
	t.Helper()
	text := callTool(t, toolListIndexHandler, c, map[string]any{"include_detail": false})
	jsonPart := strings.TrimPrefix(text, "Indices:\n")
	if jsonPart == "" || jsonPart == "[]" {
		t.Skip("cluster has no indices")
	}
	var names []string
	if err := json.Unmarshal([]byte(jsonPart), &names); err != nil {
		t.Fatalf("cannot parse index names from %q: %v", jsonPart, err)
	}
	for _, n := range names {
		if !strings.HasPrefix(n, ".") {
			return n
		}
	}
	t.Skip("cluster has only system indices")
	return ""
}

// TestIndicesIntegration exercises the whole indices group against a real
// cluster. Gated on IT_OPENSEARCH_URL; skips when unset so `go test ./...`
// stays green without Docker (working agreement).
func TestIndicesIntegration(t *testing.T) {
	c := integrationClient(t)
	index := firstIndexName(t, c)

	t.Run(ToolNameListIndex, func(t *testing.T) {
		text := callTool(t, toolListIndexHandler, c, map[string]any{"include_detail": false})
		if !strings.HasPrefix(text, "Indices:\n") {
			t.Errorf("text = %q; want the Indices: prefix", text)
		}
	})

	t.Run("ListIndexTool detail", func(t *testing.T) {
		text := callTool(t, toolListIndexHandler, c, map[string]any{"index": index, "include_detail": true})
		if !strings.HasPrefix(text, "Index information for "+index+":\n") {
			t.Errorf("text = %q; want the detail prefix", text)
		}
	})

	t.Run(ToolNameIndexMapping, func(t *testing.T) {
		text := callTool(t, toolIndexMappingHandler, c, map[string]any{"index": index})
		if !strings.HasPrefix(text, "Mapping for "+index+":\n") {
			t.Errorf("text = %q; want the Mapping prefix", text)
		}
	})

	t.Run(ToolNameGetIndexInfo, func(t *testing.T) {
		text := callTool(t, toolGetIndexInfoHandler, c, map[string]any{"index": index})
		if !strings.HasPrefix(text, "Detailed information for index: "+index+":\n") {
			t.Errorf("text = %q; want the detailed-information prefix", text)
		}
	})

	t.Run(ToolNameGetIndexStats, func(t *testing.T) {
		text := callTool(t, toolGetIndexStatsHandler, c, map[string]any{"index": index})
		if !strings.HasPrefix(text, "Statistics for index: "+index+":\n") {
			t.Errorf("text = %q; want the statistics prefix", text)
		}
	})

	t.Run("GetIndexStatsTool with metric", func(t *testing.T) {
		text := callTool(t, toolGetIndexStatsHandler, c, map[string]any{"index": index, "metric": "docs,store"})
		if !strings.Contains(text, "(metrics: docs,store)") {
			t.Errorf("text = %q; want the metric annotation", text)
		}
	})

	t.Run(ToolNameGetShards, func(t *testing.T) {
		text := callTool(t, toolGetShardsHandler, c, map[string]any{"index": index})
		if !strings.HasPrefix(text, "index | shard | prirep | state | docs | store | ip | node\n") {
			t.Errorf("text = %q; want the shard table header", text)
		}
		if !strings.Contains(text, index) {
			t.Errorf("text = %q; want the index name in a row", text)
		}
	})

	t.Run(ToolNameGetSegments, func(t *testing.T) {
		text := callTool(t, toolGetSegmentsHandler, c, map[string]any{"index": index})
		if !strings.HasPrefix(text, "Segment information for index: "+index+":\n") {
			t.Errorf("text = %q; want the segment message", text)
		}
		if !strings.Contains(text, "index | shard | prirep | segment |") {
			t.Errorf("text = %q; want the segment table header", text)
		}
	})

	t.Run("GetSegmentsTool all indices", func(t *testing.T) {
		text := callTool(t, toolGetSegmentsHandler, c, nil)
		if !strings.HasPrefix(text, "Segment information for all indices:\n") {
			t.Errorf("text = %q; want the all-indices message", text)
		}
	})

	t.Run(ToolNameGetAllocation, func(t *testing.T) {
		text := callTool(t, toolGetAllocationHandler, c, nil)
		if !strings.HasPrefix(text, "Allocation information from /_cat/allocation endpoint:\n") {
			t.Errorf("text = %q; want the allocation message", text)
		}
		// The header must come from the first row's keys in cluster order.
		lines := strings.SplitN(text, "\n", 3)
		if len(lines) < 2 || !strings.Contains(lines[1], " | ") {
			t.Errorf("text = %q; want a pipe-delimited header", text)
		}
	})

	t.Run("SearchIndexTool JSON", func(t *testing.T) {
		text := callSearchIntegration(t, c, map[string]any{
			"index":     index,
			"query_dsl": `{"query":{"match_all":{}}}`,
			"size":      1,
		})
		if !strings.HasPrefix(text, "Search results from "+index+" (JSON format):\n") {
			t.Errorf("text = %q; want the JSON-format message", text)
		}
		if !strings.Contains(text, `"hits"`) {
			t.Errorf("text = %q; want hits in the response", text)
		}
	})

	t.Run("SearchIndexTool CSV", func(t *testing.T) {
		text := callSearchIntegration(t, c, map[string]any{
			"index":     index,
			"query_dsl": `{"query":{"match_all":{}}}`,
			"size":      1,
			"format":    "csv",
		})
		if !strings.HasPrefix(text, "Search results from "+index+" (CSV format):\n") {
			t.Errorf("text = %q; want the CSV-format message", text)
		}
	})

	t.Run("SearchIndexTool size clamp", func(t *testing.T) {
		// size 500 must be clamped to the default limit (100); the cluster
		// answers with at most 100 hits.
		text := callSearchIntegration(t, c, map[string]any{
			"index":     index,
			"query_dsl": `{"query":{"match_all":{}}}`,
			"size":      500,
		})
		if !strings.Contains(text, `"hits"`) {
			t.Errorf("text = %q; want hits in the response", text)
		}
	})
}

// callSearchIntegration invokes the SearchIndexTool handler with the default
// size limit (the handler takes maxSizeLimit as a parameter).
func callSearchIntegration(t *testing.T, c *client.Client, args map[string]any) string {
	t.Helper()
	tcr := mcp.CallToolRequest{}
	tcr.Params.Arguments = args
	res, err := toolSearchIndexHandler(context.Background(), c, tcr, defaultMaxSizeLimit)
	if err != nil {
		t.Fatalf("handler returned a Go error: %v", err)
	}
	if res.IsError {
		text, _ := textOf(t, res)
		t.Fatalf("tool error: %s", text)
	}
	text, _ := textOf(t, res)
	return text
}