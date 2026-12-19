package agenticmemory

import (
	"strings"
	"testing"
)

const searchMemoryPath = "/_plugins/_ml/memory_containers/c1/memories/working/_search"

const searchResponse = `{"hits":{"hits":[{"id":"x1"}]}}`

// TestSearchAgenticMemory pins the happy path with sort: GET to
// .../memories/<type>/_search with {"query": <query>, "sort": <sort>} and the
// message "Search results (<type>):" plus the verbatim response.
func TestSearchAgenticMemoryWithSort(t *testing.T) {
	fc := startCluster(t, "3.3.0", map[string]string{
		searchMemoryPath: searchResponse,
	})
	text, isError := call(t, toolSearchAgenticMemoryHandler, fc.client(t), Config{}, map[string]any{
		"memory_container_id": "c1",
		"type":                "working",
		"query":               map[string]any{"match_all": map[string]any{}},
		"sort":                []any{map[string]any{"created_time": map[string]any{"order": "desc"}}},
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	if !strings.HasPrefix(text, "Search results (working):\n") {
		t.Fatalf("text = %q; want the Search results (working) prefix", text)
	}
	if body := text[len("Search results (working):\n"):]; body != searchResponse {
		t.Fatalf("body = %q; want the response verbatim", body)
	}
	last := fc.lastRequest(t)
	if last.Method != "GET" || last.Path != searchMemoryPath {
		t.Fatalf("request = %s %s; want GET %s", last.Method, last.Path, searchMemoryPath)
	}
	sent := decodeBody(t, last.Body)
	query, ok := sent["query"]
	if !ok {
		t.Fatalf("sent body missing \"query\": %s", last.Body)
	}
	if string(query) != `{"match_all":{}}` {
		t.Errorf("query = %s; want the query object verbatim", query)
	}
	sortRaw, ok := sent["sort"]
	if !ok {
		t.Fatalf("sent body missing \"sort\": %s", last.Body)
	}
	if string(sortRaw) != `[{"created_time":{"order":"desc"}}]` {
		t.Errorf("sort = %s; want the sort array verbatim", sortRaw)
	}
}

// TestSearchAgenticMemoryWithoutSort pins that sort is optional: when absent,
// the body carries no "sort" key.
func TestSearchAgenticMemoryWithoutSort(t *testing.T) {
	fc := startCluster(t, "3.3.0", map[string]string{
		searchMemoryPath: searchResponse,
	})
	_, isError := call(t, toolSearchAgenticMemoryHandler, fc.client(t), Config{}, map[string]any{
		"memory_container_id": "c1",
		"type":                "working",
		"query":               map[string]any{"match_all": map[string]any{}},
	})
	if isError {
		t.Fatalf("tool error")
	}
	sent := decodeBody(t, fc.lastRequest(t).Body)
	if _, ok := sent["sort"]; ok {
		t.Errorf("sent body carries \"sort\" when absent: %s", fc.lastRequest(t).Body)
	}
}

func TestSearchAgenticMemoryBadArgs(t *testing.T) {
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
				searchMemoryPath: searchResponse,
			})
			text, isError := call(t, toolSearchAgenticMemoryHandler, fc.client(t), Config{}, tt.args)
			if !isError {
				t.Fatalf("text = %q; want a tool error", text)
			}
			if !strings.Contains(text, tt.want) {
				t.Errorf("text = %q; want it to contain %q", text, tt.want)
			}
			if last := fc.lastRequest(t); last.Path == searchMemoryPath {
				t.Errorf("validation error reached the endpoint: %s %s", last.Method, last.Path)
			}
		})
	}
}

// TestSearchAgenticMemoryDefinition pins the tool-definition shape: name,
// every schema field present, and type/query required.
func TestSearchAgenticMemoryDefinition(t *testing.T) {
	tool := toolSearchAgenticMemory()
	if tool.Name != ToolNameSearchAgenticMemory {
		t.Errorf("tool name = %q; want %q", tool.Name, ToolNameSearchAgenticMemory)
	}
	props := tool.InputSchema.Properties
	if props == nil {
		t.Fatal("schema has no properties")
	}
	for _, key := range []string{"type", "query", "sort", "memory_container_id"} {
		if _, ok := props[key]; !ok {
			t.Errorf("schema missing %q", key)
		}
	}
	// sort carries item structure (field → order), per the reference's sort spec.
	items, _ := props["sort"].(map[string]any)["items"]
	if items == nil {
		t.Errorf("sort schema has no items structure")
	}
}
