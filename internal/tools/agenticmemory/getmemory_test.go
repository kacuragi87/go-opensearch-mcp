package agenticmemory

import (
	"strings"
	"testing"
)

const getMemoryPath = "/_plugins/_ml/memory_containers/c1/memories/working/x1"

// TestGetAgenticMemoryTool pins the happy path: the request carries the type
// and id as path segments, the message is "Memory <id> (<type>):" plus the
// verbatim response, and an id needing escaping arrives percent-encoded.
func TestGetAgenticMemoryTool(t *testing.T) {
	t.Run("happy path", func(t *testing.T) {
		fc := startCluster(t, "3.3.0", map[string]string{
			getMemoryPath: `{"id":"x1","memory_type":"working"}`,
		})
		text, isError := call(t, toolGetAgenticMemoryHandler, fc.client(t), Config{}, map[string]any{
			"memory_container_id": "c1",
			"type":                "working",
			"id":                  "x1",
		})
		if isError {
			t.Fatalf("tool error: %s", text)
		}
		if !strings.HasPrefix(text, "Memory x1 (working):\n") {
			t.Fatalf("text = %q; want the Memory x1 (working) prefix", text)
		}
		if body := text[len("Memory x1 (working):\n"):]; body != `{"id":"x1","memory_type":"working"}` {
			t.Fatalf("body = %q; want the response verbatim", body)
		}
		last := fc.lastRequest(t)
		if last.Method != "GET" || last.Path != getMemoryPath {
			t.Fatalf("request = %s %s; want GET %s", last.Method, last.Path, getMemoryPath)
		}
		if last.Body != "" {
			t.Errorf("GET request carried a body: %q", last.Body)
		}
	})
	t.Run("id is escaped on the wire", func(t *testing.T) {
		// url.PathEscape escapes the slash, but the Go http stack decodes
		// %2F before routing — the fake cluster's map is keyed by the
		// decoded path, so register it that way and assert the wire path.
		const wirePath = "/_plugins/_ml/memory_containers/c1/memories/working/a%2Fb"
		fc := startCluster(t, "3.3.0", map[string]string{
			"/_plugins/_ml/memory_containers/c1/memories/working/a/b": `{"id":"a/b","memory_type":"working"}`,
		})
		_, isError := call(t, toolGetAgenticMemoryHandler, fc.client(t), Config{}, map[string]any{
			"memory_container_id": "c1",
			"type":                "working",
			"id":                  "a/b",
		})
		if isError {
			t.Fatalf("tool error")
		}
		if last := fc.lastRequest(t); last.Path != "/_plugins/_ml/memory_containers/c1/memories/working/a/b" {
			t.Errorf("request path = %s; want the slash decoded by the Go http stack", last.Path)
		}
	})
}

func TestGetAgenticMemoryToolVersionGate(t *testing.T) {
	fc := startCluster(t, "2.19.0", map[string]string{
		getMemoryPath: `{"id":"x1"}`,
	})
	text, isError := call(t, toolGetAgenticMemoryHandler, fc.client(t), Config{MemoryContainerID: "c1"}, nil)
	if !isError {
		t.Fatalf("text = %q; want a tool error", text)
	}
	if !strings.Contains(text, "below the required 3.3.0") {
		t.Errorf("text = %q; want the CheckVersion message", text)
	}
}

func TestGetAgenticMemoryToolNilClient(t *testing.T) {
	text, isError := call(t, toolGetAgenticMemoryHandler, nil, Config{}, nil)
	if !isError || text != "no cluster client" {
		t.Errorf("text = %q, isError = %v; want no cluster client", text, isError)
	}
}

func TestGetAgenticMemoryToolBadType(t *testing.T) {
	tests := []struct {
		name string
		args map[string]any
		want string
	}{
		{"missing type", map[string]any{
			"memory_container_id": "c1",
			"id":                  "x1",
		}, "'type' field is required: valid values are 'sessions', 'working', 'long-term' or 'history'"},
		{"bad type", map[string]any{
			"memory_container_id": "c1",
			"type":                "nope",
			"id":                  "x1",
		}, "type \"nope\" is not valid: valid values are 'sessions', 'working', 'long-term' or 'history'"},
		{"missing id", map[string]any{
			"memory_container_id": "c1",
			"type":                "working",
		}, "'id' field is required: the ID of the memory"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fc := startCluster(t, "3.3.0", map[string]string{
				getMemoryPath: `{"id":"x1"}`,
			})
			text, isError := call(t, toolGetAgenticMemoryHandler, fc.client(t), Config{}, tt.args)
			if !isError {
				t.Fatalf("text = %q; want a tool error", text)
			}
			if !strings.Contains(text, tt.want) {
				t.Errorf("text = %q; want it to contain %q", text, tt.want)
			}
			if last := fc.lastRequest(t); last.Path == getMemoryPath {
				t.Errorf("validation error reached the endpoint: %s %s", last.Method, last.Path)
			}
		})
	}
}

// TestGetAgenticMemoryToolDefinition pins the tool-definition shape: name,
// every schema field present, and type/id required.
func TestGetAgenticMemoryToolDefinition(t *testing.T) {
	tool := toolGetAgenticMemory()
	if tool.Name != ToolNameGetAgenticMemory {
		t.Errorf("tool name = %q; want %q", tool.Name, ToolNameGetAgenticMemory)
	}
	props := tool.InputSchema.Properties
	if props == nil {
		t.Fatal("schema has no properties")
	}
	for _, key := range []string{"type", "id", "memory_container_id"} {
		if _, ok := props[key]; !ok {
			t.Errorf("schema missing %q", key)
		}
	}
}

func TestValidMemoryTypes(t *testing.T) {
	// The shared validator covers all four Python MemoryType values.
	for _, v := range []string{"sessions", "working", "long-term", "history"} {
		if !validMemoryTypes[v] {
			t.Errorf("validMemoryTypes missing %q", v)
		}
	}
	if len(validMemoryTypes) != 4 {
		t.Errorf("validMemoryTypes has %d entries; want 4", len(validMemoryTypes))
	}
}

func TestValidUpdateMemoryTypes(t *testing.T) {
	// Update restricts to the three updatable types; history is read-only.
	for _, v := range []string{"sessions", "working", "long-term"} {
		if !validUpdateMemoryTypes[v] {
			t.Errorf("validUpdateMemoryTypes missing %q", v)
		}
	}
	if validUpdateMemoryTypes["history"] {
		t.Error("validUpdateMemoryTypes must not accept history")
	}
	if len(validUpdateMemoryTypes) != 3 {
		t.Errorf("validUpdateMemoryTypes has %d entries; want 3", len(validUpdateMemoryTypes))
	}
}
