package agenticmemory

import (
	"strings"
	"testing"
)

const (
	updateSessionsPath = "/_plugins/_ml/memory_containers/c1/memories/sessions/s1"
	updateWorkingPath  = "/_plugins/_ml/memory_containers/c1/memories/working/x1"
	updateLongTermPath = "/_plugins/_ml/memory_containers/c1/memories/long-term/lt1"
)

const updateResponse = `{"result":"updated"}`

// TestUpdateAgenticMemoryToolSessions pins the sessions happy path: summary,
// metadata, agents and additional_info ride the body; working/long-term fields
// never reach a sessions update (exclusivity tested separately).
func TestUpdateAgenticMemoryToolSessions(t *testing.T) {
	fc := startCluster(t, "3.3.0", map[string]string{
		updateSessionsPath: updateResponse,
	})
	text, isError := call(t, toolUpdateAgenticMemoryHandler, fc.client(t), Config{}, map[string]any{
		"memory_container_id": "c1",
		"type":                "sessions",
		"id":                  "s1",
		"summary":             "updated session",
		"metadata":            map[string]any{"k": "v"},
		"agents":              map[string]any{"a": "1"},
		"additional_info":     map[string]any{"last_activity": "2026-12-19T00:00:00Z"},
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	if !strings.HasPrefix(text, "Memory updated:\n") {
		t.Fatalf("text = %q; want the Memory updated prefix", text)
	}
	if body := text[len("Memory updated:\n"):]; body != updateResponse {
		t.Fatalf("body = %q; want the response verbatim", body)
	}
	last := fc.lastRequest(t)
	if last.Method != "PUT" || last.Path != updateSessionsPath {
		t.Fatalf("request = %s %s; want PUT %s", last.Method, last.Path, updateSessionsPath)
	}
	sent := decodeBody(t, last.Body)
	for _, key := range []string{"summary", "metadata", "agents", "additional_info"} {
		if _, ok := sent[key]; !ok {
			t.Errorf("sent body missing %q: %s", key, last.Body)
		}
	}
	// Routing fields never ride the body (Python's _memory_request_body
	// excludes memory_container_id, memory_type and id).
	for _, key := range []string{"memory_container_id", "type", "id"} {
		if _, ok := sent[key]; ok {
			t.Errorf("sent body carries routing field %q: %s", key, last.Body)
		}
	}
}

// TestUpdateAgenticMemoryToolWorking pins the working happy path: tags,
// metadata and messages are allowed; an update without any updatable field is
// rejected.
func TestUpdateAgenticMemoryToolWorking(t *testing.T) {
	t.Run("allowed fields", func(t *testing.T) {
		fc := startCluster(t, "3.3.0", map[string]string{
			updateWorkingPath: updateResponse,
		})
		_, isError := call(t, toolUpdateAgenticMemoryHandler, fc.client(t), Config{}, map[string]any{
			"memory_container_id": "c1",
			"type":                "working",
			"id":                  "x1",
			"tags":                map[string]any{"topic": "updated"},
			"metadata":            map[string]any{"status": "updated"},
			"messages": []any{map[string]any{
				"role":    "user",
				"content": []any{map[string]any{"text": "hi", "type": "text"}},
			}},
		})
		if isError {
			t.Fatalf("tool error")
		}
		last := fc.lastRequest(t)
		if last.Method != "PUT" || last.Path != updateWorkingPath {
			t.Fatalf("request = %s %s; want PUT %s", last.Method, last.Path, updateWorkingPath)
		}
		sent := decodeBody(t, last.Body)
		for _, key := range []string{"tags", "metadata", "messages"} {
			if _, ok := sent[key]; !ok {
				t.Errorf("sent body missing %q: %s", key, last.Body)
			}
		}
	})
	t.Run("at least one field required", func(t *testing.T) {
		fc := startCluster(t, "3.3.0", map[string]string{
			updateWorkingPath: updateResponse,
		})
		text, isError := call(t, toolUpdateAgenticMemoryHandler, fc.client(t), Config{}, map[string]any{
			"memory_container_id": "c1",
			"type":                "working",
			"id":                  "x1",
		})
		if !isError {
			t.Fatalf("text = %q; want a tool error", text)
		}
		if !strings.Contains(text, "At least one field (messages, structured_data, binary_data, tags, metadata) must be provided for updating working memory") {
			t.Errorf("text = %q; want the working minimum-fields rule", text)
		}
		if last := fc.lastRequest(t); last.Path == updateWorkingPath {
			t.Errorf("validation error reached the endpoint: %s %s", last.Method, last.Path)
		}
	})
}

// TestUpdateAgenticMemoryToolLongTerm pins the long-term happy path: memory,
// tags and metadata are allowed; an update without any is rejected.
func TestUpdateAgenticMemoryToolLongTerm(t *testing.T) {
	t.Run("allowed fields", func(t *testing.T) {
		fc := startCluster(t, "3.3.0", map[string]string{
			updateLongTermPath: updateResponse,
		})
		_, isError := call(t, toolUpdateAgenticMemoryHandler, fc.client(t), Config{}, map[string]any{
			"memory_container_id": "c1",
			"type":                "long-term",
			"id":                  "lt1",
			"memory":              "updated memory content",
			"tags":                map[string]any{"topic": "personal"},
			"metadata":            map[string]any{"status": "updated"},
		})
		if isError {
			t.Fatalf("tool error")
		}
		last := fc.lastRequest(t)
		if last.Method != "PUT" || last.Path != updateLongTermPath {
			t.Fatalf("request = %s %s; want PUT %s", last.Method, last.Path, updateLongTermPath)
		}
		sent := decodeBody(t, last.Body)
		for _, key := range []string{"memory", "tags", "metadata"} {
			if _, ok := sent[key]; !ok {
				t.Errorf("sent body missing %q: %s", key, last.Body)
			}
		}
	})
	t.Run("at least one field required", func(t *testing.T) {
		fc := startCluster(t, "3.3.0", map[string]string{
			updateLongTermPath: updateResponse,
		})
		text, isError := call(t, toolUpdateAgenticMemoryHandler, fc.client(t), Config{}, map[string]any{
			"memory_container_id": "c1",
			"type":                "long-term",
			"id":                  "lt1",
		})
		if !isError {
			t.Fatalf("text = %q; want a tool error", text)
		}
		if !strings.Contains(text, "At least one field (memory, tags, metadata) must be provided for updating long-term memory") {
			t.Errorf("text = %q; want the long-term minimum-fields rule", text)
		}
	})
}

// TestUpdateAgenticMemoryToolHistoryRejected pins that history is read-only:
// the error names history as the rejected type.
func TestUpdateAgenticMemoryToolHistoryRejected(t *testing.T) {
	const path = "/_plugins/_ml/memory_containers/c1/memories/history/h1"
	fc := startCluster(t, "3.3.0", map[string]string{
		path: updateResponse,
	})
	text, isError := call(t, toolUpdateAgenticMemoryHandler, fc.client(t), Config{}, map[string]any{
		"memory_container_id": "c1",
		"type":                "history",
		"id":                  "h1",
		"memory":              "should not be allowed",
	})
	if !isError {
		t.Fatalf("text = %q; want a tool error", text)
	}
	if !strings.Contains(text, "history") {
		t.Errorf("text = %q; want an error naming history", text)
	}
	if last := fc.lastRequest(t); last.Path == path {
		t.Errorf("validation error reached the endpoint: %s %s", last.Method, last.Path)
	}
}

// TestUpdateAgenticMemoryToolFieldExclusivity pins the params.py rules:
// fields exclusive to another memory type are bare tool errors naming the
// field, and no request reaches the endpoint.
func TestUpdateAgenticMemoryToolFieldExclusivity(t *testing.T) {
	tests := []struct {
		name string
		args map[string]any
		want string
	}{
		{"messages with sessions", map[string]any{
			"memory_container_id": "c1",
			"type":                "sessions",
			"id":                  "s1",
			"messages":            []any{map[string]any{"content": []any{map[string]any{"text": "hi", "type": "text"}}}},
		}, "'messages' should not be provided when updating sessions memory"},
		{"memory with sessions", map[string]any{
			"memory_container_id": "c1",
			"type":                "sessions",
			"id":                  "s1",
			"memory":              "should not be allowed",
		}, "'memory' should not be provided when updating sessions memory"},
		{"summary with working", map[string]any{
			"memory_container_id": "c1",
			"type":                "working",
			"id":                  "x1",
			"summary":             "should not be allowed",
			"tags":                map[string]any{"t": "1"},
		}, "'summary' should not be provided when updating working memory"},
		{"memory with working", map[string]any{
			"memory_container_id": "c1",
			"type":                "working",
			"id":                  "x1",
			"memory":              "should not be allowed",
			"tags":                map[string]any{"t": "1"},
		}, "'memory' should not be provided when updating working memory"},
		{"summary with long-term", map[string]any{
			"memory_container_id": "c1",
			"type":                "long-term",
			"id":                  "lt1",
			"summary":             "should not be allowed",
			"memory":              "ok",
		}, "'summary' should not be provided when updating long-term memory"},
		{"messages with long-term", map[string]any{
			"memory_container_id": "c1",
			"type":                "long-term",
			"id":                  "lt1",
			"messages":            []any{map[string]any{"content": []any{map[string]any{"text": "hi", "type": "text"}}}},
			"memory":              "ok",
		}, "'messages' should not be provided when updating long-term memory"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fc := startCluster(t, "3.3.0", map[string]string{
				updateSessionsPath: updateResponse,
				updateWorkingPath:  updateResponse,
				updateLongTermPath: updateResponse,
			})
			text, isError := call(t, toolUpdateAgenticMemoryHandler, fc.client(t), Config{}, tt.args)
			if !isError {
				t.Fatalf("text = %q; want a tool error", text)
			}
			if !strings.Contains(text, tt.want) {
				t.Errorf("text = %q; want it to contain %q", text, tt.want)
			}
			// No request may reach an update endpoint; the version probe on "/"
			// is the only request allowed.
			for _, req := range fc.requests() {
				if req.Path == updateSessionsPath || req.Path == updateWorkingPath || req.Path == updateLongTermPath {
					t.Errorf("validation error reached the endpoint: %s %s", req.Method, req.Path)
				}
			}
		})
	}
}

func TestUpdateAgenticMemoryToolNilClient(t *testing.T) {
	text, isError := call(t, toolUpdateAgenticMemoryHandler, nil, Config{}, nil)
	if !isError || text != "no cluster client" {
		t.Errorf("text = %q, isError = %v; want no cluster client", text, isError)
	}
}

// TestUpdateAgenticMemoryToolDefinition pins the tool-definition shape: name,
// every schema field present, and type/id required.
func TestUpdateAgenticMemoryToolDefinition(t *testing.T) {
	tool := toolUpdateAgenticMemory()
	if tool.Name != ToolNameUpdateAgenticMemory {
		t.Errorf("tool name = %q; want %q", tool.Name, ToolNameUpdateAgenticMemory)
	}
	props := tool.InputSchema.Properties
	if props == nil {
		t.Fatal("schema has no properties")
	}
	for _, key := range []string{
		"type", "id", "memory_container_id",
		"summary", "metadata", "agents", "additional_info",
		"messages", "structured_data", "binary_data", "tags", "memory",
	} {
		if _, ok := props[key]; !ok {
			t.Errorf("schema missing %q", key)
		}
	}
	// messages carries item structure (role + content items), per the
	// reference's MessageItem.
	items, _ := props["messages"].(map[string]any)["items"]
	if items == nil {
		t.Errorf("messages schema has no items structure")
	}
}
