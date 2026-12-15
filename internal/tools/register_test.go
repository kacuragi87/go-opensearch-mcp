package tools_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/indices"
	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// TestSearchIndexMaxSizeLimitOverride pins the config chain: an override on
// SearchIndexTool.MaxSizeLimit clamps the request size below the default 100.
func TestSearchIndexMaxSizeLimitOverride(t *testing.T) {
	var searchBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/":
			_, _ = w.Write([]byte(`{"version":{"number":"2.19.0","distribution":"opensearch"}}`))
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "_search"):
			buf := new(bytes.Buffer)
			_, _ = buf.ReadFrom(r.Body)
			searchBody = buf.String()
			_, _ = w.Write([]byte(`{"took":1,"hits":{"hits":[]}}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	c, err := client.New(client.Config{URL: []string{srv.URL}, SSLVerify: false}, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer c.Close()

	maxSize := 20
	cfg := tools.Config{
		Indices: indices.Config{
			SearchIndex: indices.SearchIndexConfig{MaxSizeLimit: &maxSize},
		},
	}

	s := mcpgo.NewMCPServer("test", "dev")
	tools.Register(s, c, cfg)

	tcr := mcp.CallToolRequest{}
	tcr.Params.Name = indices.ToolNameSearchIndex
	tcr.Params.Arguments = map[string]any{
		"index":     "my-index",
		"query_dsl": `{"match_all":{}}`,
		"size":      500,
	}
	tool := s.ListTools()[indices.ToolNameSearchIndex]
	if tool == nil {
		t.Fatal("SearchIndexTool not registered")
	}
	res, err := tool.Handler(context.Background(), tcr)
	if err != nil {
		t.Fatalf("handler returned a Go error: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %v", res.Content)
	}
	// The override (20) beats the default (100).
	if !strings.Contains(searchBody, `"size":20`) {
		t.Errorf("search body = %q; want size clamped to the override 20", searchBody)
	}
	// Sanity: the body is valid JSON with the query.
	var m map[string]any
	if err := json.Unmarshal([]byte(searchBody), &m); err != nil {
		t.Fatalf("search body is not valid JSON: %v", err)
	}
}
