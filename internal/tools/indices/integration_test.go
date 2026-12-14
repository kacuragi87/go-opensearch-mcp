package indices

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/kacuragi87/go-opensearch-mcp/internal/client"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

// TestIndicesIntegration exercises ListIndexTool and IndexMappingTool against
// a real cluster. It is gated on IT_OPENSEARCH_URL and skips when the env is
// unset, so `go test ./...` stays green without Docker (working agreement).
func TestIndicesIntegration(t *testing.T) {
	url := os.Getenv("IT_OPENSEARCH_URL")
	if url == "" {
		t.Skip("IT_OPENSEARCH_URL not set; skipping integration test")
	}

	c, err := client.New(client.Config{
		URL:       []string{url},
		SSLVerify: false,
		Timeout:   10_000_000_000, // 10s
	}, nil)
	if err != nil {
		t.Fatalf("client.New: %v", err)
	}
	defer c.Close()

	t.Run("ListIndexTool", func(t *testing.T) {
		tcr := mcp.CallToolRequest{}
		tcr.Params.Arguments = map[string]any{"include_detail": false}
		res, err := toolListIndexHandler(context.Background(), c, tcr)
		if err != nil {
			t.Fatalf("handler error: %v", err)
		}
		if res.IsError {
			t.Fatalf("tool error: %v", res.Content)
		}
		text, _ := textOf(t, res)
		if !strings.HasPrefix(text, "Indices:\n") {
			t.Errorf("text = %q; want the Indices: prefix", text)
		}
	})

	t.Run("IndexMappingTool", func(t *testing.T) {
		// Find an index to map: list first, take the first name.
		tcr := mcp.CallToolRequest{}
		tcr.Params.Arguments = map[string]any{"include_detail": false}
		res, err := toolListIndexHandler(context.Background(), c, tcr)
		if err != nil {
			t.Fatalf("list error: %v", err)
		}
		if res.IsError {
			t.Fatalf("list tool error: %v", res.Content)
		}
		text, _ := textOf(t, res)
		// The names-only output is `Indices:\n["a","b"]`; extract the first name.
		jsonPart := strings.TrimPrefix(text, "Indices:\n")
		if jsonPart == "" || jsonPart == "[]" {
			t.Skip("cluster has no indices; skipping mapping test")
		}
		// Minimal parse: the first quoted string after the opening bracket.
		start := strings.Index(jsonPart, `"`)
		if start < 0 {
			t.Fatalf("cannot parse index name from %q", jsonPart)
		}
		end := strings.Index(jsonPart[start+1:], `"`)
		if end < 0 {
			t.Fatalf("cannot parse index name from %q", jsonPart)
		}
		name := jsonPart[start+1 : start+1+end]

		tcr2 := mcp.CallToolRequest{}
		tcr2.Params.Arguments = map[string]any{"index": name}
		res2, err := toolIndexMappingHandler(context.Background(), c, tcr2)
		if err != nil {
			t.Fatalf("mapping error: %v", err)
		}
		if res2.IsError {
			t.Fatalf("mapping tool error: %v", res2.Content)
		}
		text2, _ := textOf(t, res2)
		if !strings.HasPrefix(text2, "Mapping for "+name+":\n") {
			t.Errorf("text = %q; want the Mapping for %s prefix", text2, name)
		}
	})
}
