package agenticmemory

import (
	"strings"
	"testing"
)

const deleteByIDPath = "/_plugins/_ml/memory_containers/c1/memories/working/x1"

const deleteResponse = `{"result":"deleted"}`

// TestDeleteAgenticMemoryByID pins the happy path: the request carries the
// type and id as path segments, the message is "Memory deleted:" plus the
// verbatim response.
func TestDeleteAgenticMemoryByID(t *testing.T) {
	fc := startCluster(t, "3.3.0", map[string]string{
		deleteByIDPath: deleteResponse,
	})
	text, isError := call(t, toolDeleteAgenticMemoryByIDHandler, fc.client(t), Config{}, map[string]any{
		"memory_container_id": "c1",
		"type":                "working",
		"id":                  "x1",
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	if !strings.HasPrefix(text, "Memory deleted:\n") {
		t.Fatalf("text = %q; want the Memory deleted prefix", text)
	}
	if body := text[len("Memory deleted:\n"):]; body != deleteResponse {
		t.Fatalf("body = %q; want the response verbatim", body)
	}
	last := fc.lastRequest(t)
	if last.Method != "DELETE" || last.Path != deleteByIDPath {
		t.Fatalf("request = %s %s; want DELETE %s", last.Method, last.Path, deleteByIDPath)
	}
	if last.Body != "" {
		t.Errorf("DELETE request carried a body: %q", last.Body)
	}
}

func TestDeleteAgenticMemoryByIDVersionGate(t *testing.T) {
	fc := startCluster(t, "2.19.0", map[string]string{
		deleteByIDPath: deleteResponse,
	})
	text, isError := call(t, toolDeleteAgenticMemoryByIDHandler, fc.client(t), Config{MemoryContainerID: "c1"}, nil)
	if !isError {
		t.Fatalf("text = %q; want a tool error", text)
	}
	if !strings.Contains(text, "below the required 3.3.0") {
		t.Errorf("text = %q; want the CheckVersion message", text)
	}
}

func TestDeleteAgenticMemoryByIDNilClient(t *testing.T) {
	text, isError := call(t, toolDeleteAgenticMemoryByIDHandler, nil, Config{}, nil)
	if !isError || text != "no cluster client" {
		t.Errorf("text = %q, isError = %v; want no cluster client", text, isError)
	}
}

func TestDeleteAgenticMemoryByIDBadArgs(t *testing.T) {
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
		}, "'id' field is required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fc := startCluster(t, "3.3.0", map[string]string{
				deleteByIDPath: deleteResponse,
			})
			text, isError := call(t, toolDeleteAgenticMemoryByIDHandler, fc.client(t), Config{}, tt.args)
			if !isError {
				t.Fatalf("text = %q; want a tool error", text)
			}
			if !strings.Contains(text, tt.want) {
				t.Errorf("text = %q; want it to contain %q", text, tt.want)
			}
			if last := fc.lastRequest(t); last.Path == deleteByIDPath {
				t.Errorf("validation error reached the endpoint: %s %s", last.Method, last.Path)
			}
		})
	}
}

// TestDeleteAgenticMemoryByIDDefinition pins the tool-definition shape: name,
// every schema field present, and type/id required.
func TestDeleteAgenticMemoryByIDDefinition(t *testing.T) {
	tool := toolDeleteAgenticMemoryByID()
	if tool.Name != ToolNameDeleteAgenticMemoryByID {
		t.Errorf("tool name = %q; want %q", tool.Name, ToolNameDeleteAgenticMemoryByID)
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
