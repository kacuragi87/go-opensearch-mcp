package core

import (
	"strings"
	"testing"
)

func TestGenericOpenSearchAPITool(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/_cat/indices": `[{"index":"dev"}]`,
	})
	text, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path": "/_cat/indices",
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	want := "OpenSearch API Response (GET /_cat/indices):\n[{\"index\":\"dev\"}]"
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
	if last := fc.lastRequest(t); last.Path != "/_cat/indices" || last.Method != "GET" {
		t.Errorf("request = %s %s; want GET /_cat/indices", last.Method, last.Path)
	}
}

func TestGenericOpenSearchAPIQueryParams(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/dev/_search": `{"hits":{"hits":[]}}`,
	})
	text, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":         "/dev/_search",
		"method":       "GET",
		"query_params": map[string]any{"size": 5},
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	if !strings.Contains(text, " with query params: map[size:5]") {
		t.Errorf("text = %q; want the query-params suffix", text)
	}
	if last := fc.lastRequest(t); last.Query != "size=5" {
		t.Errorf("query = %q; want size=5", last.Query)
	}
}

func TestGenericOpenSearchAPIPOSTBody(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/dev/_doc": `{"_index":"dev"}`,
	})
	text, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":   "/dev/_doc",
		"method": "POST",
		"body":   map[string]any{"title": "x"},
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	last := fc.lastRequest(t)
	if last.Method != "POST" {
		t.Errorf("method = %q; want POST", last.Method)
	}
	if last.Body != `{"title":"x"}` {
		t.Errorf("body = %q; want {\"title\":\"x\"}", last.Body)
	}
}

func TestGenericOpenSearchAPIInvalidMethod(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/x": `{}`,
	})
	text, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path":   "/x",
		"method": "FETCH",
	})
	if !isError {
		t.Fatalf("text = %q; want a tool error", text)
	}
	if !strings.Contains(text, "Invalid HTTP method") {
		t.Errorf("text = %q; want the invalid-method message", text)
	}
}

func TestGenericOpenSearchAPIInvalidPath(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/x": `{}`,
	})
	text, isError := call(t, toolGenericOpenSearchAPIHandler, fc.client(t), map[string]any{
		"path": "x",
	})
	if !isError {
		t.Fatalf("text = %q; want a tool error", text)
	}
	if !strings.Contains(text, `API path must start with "/"`) {
		t.Errorf("text = %q; want the path-prefix message", text)
	}
}

func TestGenericOpenSearchAPINilClient(t *testing.T) {
	text, isError := call(t, toolGenericOpenSearchAPIHandler, nil, nil)
	if !isError || text != "no cluster client" {
		t.Errorf("text = %q, isError = %v; want no cluster client", text, isError)
	}
}
