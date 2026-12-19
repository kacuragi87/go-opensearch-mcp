package core

import (
	"strings"
	"testing"
)

func TestPPLQueryTool(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/_plugins/_ppl": `{"schema":[],"datarows":[["a"]]}`,
	})
	text, isError := call(t, toolPPLQueryHandler, fc.client(t), map[string]any{
		"query": "source=dev | head 1",
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	want := "PPL query results:\n{\"schema\":[],\"datarows\":[[\"a\"]]}"
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
	if last := fc.lastRequest(t); last.Path != "/_plugins/_ppl" || last.Method != "POST" {
		t.Errorf("request = %s %s; want POST /_plugins/_ppl", last.Method, last.Path)
	}
	// jdbc is the default and must not be sent as a param.
	if last := fc.lastRequest(t); last.Query != "" {
		t.Errorf("query = %q; want none (jdbc default)", last.Query)
	}
}

func TestPPLQueryToolFormatCSV(t *testing.T) {
	fc := startCluster(t, "", map[string]string{
		"/_plugins/_ppl": `{"schema":[],"datarows":[["a"]]}`,
	})
	text, isError := call(t, toolPPLQueryHandler, fc.client(t), map[string]any{
		"query":  "source=dev | head 1",
		"format": "csv",
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	if last := fc.lastRequest(t); last.Query != "format=csv" {
		t.Errorf("query = %q; want format=csv", last.Query)
	}
}

// TestPPLQueryToolVersionGate pins the 2.0.0 gate: a cluster reporting 1.9.0
// is rejected with the CheckVersion message.
func TestPPLQueryToolVersionGate(t *testing.T) {
	fc := startCluster(t, "1.9.0", map[string]string{
		"/_plugins/_ppl": `{"schema":[],"datarows":[["a"]]}`,
	})
	text, isError := call(t, toolPPLQueryHandler, fc.client(t), map[string]any{
		"query": "source=dev | head 1",
	})
	if !isError {
		t.Fatalf("text = %q; want a tool error", text)
	}
	if !strings.Contains(text, "below the required 2.0.0") {
		t.Errorf("text = %q; want the CheckVersion message", text)
	}
}

func TestPPLQueryToolNilClient(t *testing.T) {
	text, isError := call(t, toolPPLQueryHandler, nil, nil)
	if !isError || text != "no cluster client" {
		t.Errorf("text = %q, isError = %v; want no cluster client", text, isError)
	}
}
