package agenticmemory

import (
	"context"
	"strings"
	"testing"
)

const deleteByQueryPath = "/_plugins/_ml/memory_containers/c1/memories/working/_delete_by_query"

// TestDeleteAgenticMemoryByQuery pins the happy path: POST to
// .../memories/<type>/_delete_by_query with {"query": <query>} and the message
// "Memories deleted by query:" plus the verbatim response.
func TestDeleteAgenticMemoryByQuery(t *testing.T) {
	fc := startCluster(t, "3.3.0", map[string]string{
		deleteByQueryPath: deleteResponse,
	})
	text, isError := call(t, toolDeleteAgenticMemoryByQueryHandler, fc.client(t), Config{}, map[string]any{
		"memory_container_id": "c1",
		"type":                "working",
		"query":               map[string]any{"match": map[string]any{"owner_id": "admin"}},
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	if !strings.HasPrefix(text, "Memories deleted by query:\n") {
		t.Fatalf("text = %q; want the Memories deleted by query prefix", text)
	}
	if body := text[len("Memories deleted by query:\n"):]; body != deleteResponse {
		t.Fatalf("body = %q; want the response verbatim", body)
	}
	last := fc.lastRequest(t)
	if last.Method != "POST" || last.Path != deleteByQueryPath {
		t.Fatalf("request = %s %s; want POST %s", last.Method, last.Path, deleteByQueryPath)
	}
	sent := decodeBody(t, last.Body)
	query, ok := sent["query"]
	if !ok {
		t.Fatalf("sent body missing \"query\": %s", last.Body)
	}
	if string(query) != `{"match":{"owner_id":"admin"}}` {
		t.Errorf("query = %s; want the query object verbatim", query)
	}
	// Routing fields never ride the body.
	for _, key := range []string{"memory_container_id", "type"} {
		if _, ok := sent[key]; ok {
			t.Errorf("sent body carries routing field %q: %s", key, last.Body)
		}
	}
}

// TestDeleteAgenticMemoryByQueryRawBytes pins that the query bytes ride
// verbatim: a big integer keeps its literal form instead of the float64
// round-trip mcp-go's Arguments decode would give it.
func TestDeleteAgenticMemoryByQueryRawBytes(t *testing.T) {
	fc := startCluster(t, "3.3.0", map[string]string{
		deleteByQueryPath: deleteResponse,
	})
	tcr := tcrWithRaw(t, `{"memory_container_id":"c1","type":"working","query":{"term":{"version":9007199254740993}}}`)
	res, err := toolDeleteAgenticMemoryByQueryHandler(context.Background(), fc.client(t), Config{}, tcr)
	if err != nil {
		t.Fatalf("handler returned a Go error: %v", err)
	}
	if _, isError := textOf(t, res); isError {
		t.Fatalf("tool error")
	}
	last := fc.lastRequest(t)
	if !strings.Contains(last.Body, `"version":9007199254740993`) {
		t.Errorf("body = %s; want the big integer verbatim", last.Body)
	}
}

func TestDeleteAgenticMemoryByQueryBadArgs(t *testing.T) {
	tests := []struct {
		name string
		args map[string]any
		want string
	}{
		{"missing type", map[string]any{
			"memory_container_id": "c1",
			"query":               map[string]any{"match_all": map[string]any{}},
		}, "'type' field is required: valid values are 'sessions', 'working', 'long-term' or 'history'"},
		{"bad type", map[string]any{
			"memory_container_id": "c1",
			"type":                "nope",
			"query":               map[string]any{"match_all": map[string]any{}},
		}, "type \"nope\" is not valid: valid values are 'sessions', 'working', 'long-term' or 'history'"},
		{"missing query", map[string]any{
			"memory_container_id": "c1",
			"type":                "working",
		}, "'query' field is required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fc := startCluster(t, "3.3.0", map[string]string{
				deleteByQueryPath: deleteResponse,
			})
			text, isError := call(t, toolDeleteAgenticMemoryByQueryHandler, fc.client(t), Config{}, tt.args)
			if !isError {
				t.Fatalf("text = %q; want a tool error", text)
			}
			if !strings.Contains(text, tt.want) {
				t.Errorf("text = %q; want it to contain %q", text, tt.want)
			}
			if last := fc.lastRequest(t); last.Path == deleteByQueryPath {
				t.Errorf("validation error reached the endpoint: %s %s", last.Method, last.Path)
			}
		})
	}
}

// TestDeleteAgenticMemoryByQueryDefinition pins the tool-definition shape:
// name, every schema field present, and type/query required.
func TestDeleteAgenticMemoryByQueryDefinition(t *testing.T) {
	tool := toolDeleteAgenticMemoryByQuery()
	if tool.Name != ToolNameDeleteAgenticMemoryByQuery {
		t.Errorf("tool name = %q; want %q", tool.Name, ToolNameDeleteAgenticMemoryByQuery)
	}
	props := tool.InputSchema.Properties
	if props == nil {
		t.Fatal("schema has no properties")
	}
	for _, key := range []string{"type", "query", "memory_container_id"} {
		if _, ok := props[key]; !ok {
			t.Errorf("schema missing %q", key)
		}
	}
}
