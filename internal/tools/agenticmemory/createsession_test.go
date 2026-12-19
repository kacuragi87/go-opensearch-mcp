package agenticmemory

import (
	"encoding/json"
	"strings"
	"testing"
)

const createSessionPath = "/_plugins/_ml/memory_containers/c1/memories/sessions"

// TestCreateAgenticMemorySessionTool pins the happy path: all four fields ride
// the request body and memory_container_id never reaches it.
func TestCreateAgenticMemorySessionTool(t *testing.T) {
	fc := startCluster(t, "3.3.0", map[string]string{
		createSessionPath: `{"id":"s1","version":1}`,
	})
	text, isError := call(t, toolCreateAgenticMemorySessionHandler, fc.client(t), Config{}, map[string]any{
		"memory_container_id": "c1",
		"session_id":          "s1",
		"summary":             "test session",
		"metadata":            map[string]any{"k": "v"},
		"namespace":           map[string]any{"user_id": "bob"},
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	if !strings.HasPrefix(text, "Session created:\n") {
		t.Fatalf("text = %q; want the Session created prefix", text)
	}
	if body := text[len("Session created:\n"):]; body != `{"id":"s1","version":1}` {
		t.Fatalf("body = %q; want the response verbatim", body)
	}
	last := fc.lastRequest(t)
	if last.Method != "POST" || last.Path != createSessionPath {
		t.Fatalf("request = %s %s; want POST %s", last.Method, last.Path, createSessionPath)
	}
	var sent map[string]json.RawMessage
	if err := json.Unmarshal([]byte(last.Body), &sent); err != nil {
		t.Fatalf("sent body %q: %v", last.Body, err)
	}
	for _, key := range []string{"session_id", "summary", "metadata", "namespace"} {
		if _, ok := sent[key]; !ok {
			t.Errorf("sent body missing %q: %s", key, last.Body)
		}
	}
	if _, ok := sent["memory_container_id"]; ok {
		t.Errorf("sent body carries memory_container_id: %s", last.Body)
	}
}

func TestCreateAgenticMemorySessionToolVersionGate(t *testing.T) {
	fc := startCluster(t, "2.19.0", map[string]string{
		createSessionPath: `{"id":"s1"}`,
	})
	text, isError := call(t, toolCreateAgenticMemorySessionHandler, fc.client(t), Config{MemoryContainerID: "c1"}, nil)
	if !isError {
		t.Fatalf("text = %q; want a tool error", text)
	}
	if !strings.Contains(text, "below the required 3.3.0") {
		t.Errorf("text = %q; want the CheckVersion message", text)
	}
}

func TestCreateAgenticMemorySessionToolNilClient(t *testing.T) {
	text, isError := call(t, toolCreateAgenticMemorySessionHandler, nil, Config{}, nil)
	if !isError || text != "no cluster client" {
		t.Errorf("text = %q, isError = %v; want no cluster client", text, isError)
	}
}

func TestCreateAgenticMemorySessionToolContainerIDFromConfig(t *testing.T) {
	const path = "/_plugins/_ml/memory_containers/cfg/memories/sessions"
	fc := startCluster(t, "3.3.0", map[string]string{
		path: `{"id":"s1"}`,
	})
	_, isError := call(t, toolCreateAgenticMemorySessionHandler, fc.client(t), Config{MemoryContainerID: "cfg"}, nil)
	if isError {
		t.Fatalf("no call args and config ID present; want success")
	}
	if last := fc.lastRequest(t); last.Path != path {
		t.Errorf("request path = %s; want %s", last.Path, path)
	}
}

// TestCreateAgenticMemorySessionToolDefinition pins the tool-definition shape:
// name, every schema field present, and memory_container_id NOT required (the
// config/env injection contract).
func TestCreateAgenticMemorySessionToolDefinition(t *testing.T) {
	tool := toolCreateAgenticMemorySession()
	if tool.Name != ToolNameCreateAgenticMemorySession {
		t.Errorf("tool name = %q; want %q", tool.Name, ToolNameCreateAgenticMemorySession)
	}
	props := tool.InputSchema.Properties
	if props == nil {
		t.Fatal("schema has no properties")
	}
	for _, key := range []string{"session_id", "summary", "metadata", "namespace", "memory_container_id"} {
		if _, ok := props[key]; !ok {
			t.Errorf("schema missing %q", key)
		}
	}
	if req := tool.InputSchema.Required; len(req) > 0 {
		t.Errorf("Required = %v; want none (memory_container_id injects from config)", req)
	}
}
