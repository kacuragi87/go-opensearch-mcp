package agenticmemory

import (
	"encoding/json"
	"strings"
	"testing"
)

const addMemoriesPath = "/_plugins/_ml/memory_containers/c1/memories"

const memoryResponse = `{"response":{"operation_type":"add","message_type":"conversational"}}`

// TestAddAgenticMemoriesToolConversational pins the conversational happy path:
// the messages ride the request body byte-exactly, the optional fields follow
// their call fields, and memory_container_id never reaches the body.
func TestAddAgenticMemoriesToolConversational(t *testing.T) {
	fc := startCluster(t, "3.3.0", map[string]string{
		addMemoriesPath: memoryResponse,
	})
	text, isError := call(t, toolAddAgenticMemoriesHandler, fc.client(t), Config{}, map[string]any{
		"memory_container_id": "c1",
		"payload_type":        "conversational",
		"messages": []any{map[string]any{
			"role":    "user",
			"content": []any{map[string]any{"text": "I like swimming", "type": "text"}},
		}},
		"namespace": map[string]any{"user_id": "bob"},
		"metadata":  map[string]any{"k": "v"},
		"tags":      map[string]any{"t": "1"},
	})
	if isError {
		t.Fatalf("tool error: %s", text)
	}
	if !strings.HasPrefix(text, "Memories added:\n") {
		t.Fatalf("text = %q; want the Memories added prefix", text)
	}
	if body := text[len("Memories added:\n"):]; body != memoryResponse {
		t.Fatalf("body = %q; want the response verbatim", body)
	}
	last := fc.lastRequest(t)
	if last.Method != "POST" || last.Path != addMemoriesPath {
		t.Fatalf("request = %s %s; want POST %s", last.Method, last.Path, addMemoriesPath)
	}
	sent := decodeBody(t, last.Body)
	for _, key := range []string{"payload_type", "messages", "namespace", "metadata", "tags"} {
		if _, ok := sent[key]; !ok {
			t.Errorf("sent body missing %q: %s", key, last.Body)
		}
	}
	if _, ok := sent["memory_container_id"]; ok {
		t.Errorf("sent body carries memory_container_id: %s", last.Body)
	}
	// messages must keep the exact bytes rawField gave (no float round-trip).
	if string(sent["messages"]) != `[{"content":[{"text":"I like swimming","type":"text"}],"role":"user"}]` &&
		string(sent["messages"]) != `[{"role":"user","content":[{"text":"I like swimming","type":"text"}]}]` {
		t.Errorf("sent messages = %s; want the call's exact array bytes", sent["messages"])
	}
}

// TestAddAgenticMemoriesToolData pins the data happy path: structured_data
// rides the body; binary_data is allowed alongside it.
func TestAddAgenticMemoriesToolData(t *testing.T) {
	fc := startCluster(t, "3.3.0", map[string]string{
		addMemoriesPath: memoryResponse,
	})
	_, isError := call(t, toolAddAgenticMemoriesHandler, fc.client(t), Config{MemoryContainerID: "c1"}, map[string]any{
		"payload_type":    "data",
		"structured_data": map[string]any{"key": "value"},
		"binary_data":     "aGVsbG8=",
	})
	if isError {
		t.Fatalf("tool error")
	}
	last := fc.lastRequest(t)
	if last.Method != "POST" || last.Path != addMemoriesPath {
		t.Fatalf("request = %s %s; want POST %s", last.Method, last.Path, addMemoriesPath)
	}
	sent := decodeBody(t, last.Body)
	if string(sent["structured_data"]) != `{"key":"value"}` {
		t.Errorf("sent structured_data = %s; want {\"key\":\"value\"}", sent["structured_data"])
	}
	if string(sent["binary_data"]) != `"aGVsbG8="` {
		t.Errorf("sent binary_data = %s; want \"aGVsbG8=\"", sent["binary_data"])
	}
	if _, ok := sent["messages"]; ok {
		t.Errorf("sent body carries messages: %s", last.Body)
	}
}

// TestAddAgenticMemoriesToolValidation pins the params.py parity rules: bare
// tool errors naming the violated rule, and no request reaches the endpoint.
func TestAddAgenticMemoriesToolValidation(t *testing.T) {
	msgs := []any{map[string]any{"content": []any{map[string]any{"text": "hi", "type": "text"}}}}
	tests := []struct {
		name string
		args map[string]any
		want string
	}{
		{"missing messages for conversational", map[string]any{
			"memory_container_id": "c1",
			"payload_type":        "conversational",
		}, "'messages' field is required when payload_type is 'conversational'"},
		{"structured_data with conversational", map[string]any{
			"memory_container_id": "c1",
			"payload_type":        "conversational",
			"messages":            msgs,
			"structured_data":     map[string]any{"k": "v"},
		}, "'structured_data' should not be provided when payload_type is 'conversational'"},
		{"missing structured_data for data", map[string]any{
			"memory_container_id": "c1",
			"payload_type":        "data",
		}, "'structured_data' field is required when payload_type is 'data'"},
		{"messages with data", map[string]any{
			"memory_container_id": "c1",
			"payload_type":        "data",
			"messages":            msgs,
			"structured_data":     map[string]any{"k": "v"},
		}, "'messages' should not be provided when payload_type is 'data'"},
		{"bad payload_type", map[string]any{
			"memory_container_id": "c1",
			"payload_type":        "nope",
			"messages":            msgs,
		}, "payload_type \"nope\" is not valid: valid values are 'conversational' or 'data'"},
		{"missing payload_type", map[string]any{
			"memory_container_id": "c1",
			"messages":            msgs,
		}, "'payload_type' field is required: valid values are 'conversational' or 'data'"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fc := startCluster(t, "3.3.0", map[string]string{
				addMemoriesPath: memoryResponse,
			})
			text, isError := call(t, toolAddAgenticMemoriesHandler, fc.client(t), Config{}, tt.args)
			if !isError {
				t.Fatalf("text = %q; want a tool error", text)
			}
			if !strings.Contains(text, tt.want) {
				t.Errorf("text = %q; want it to contain %q", text, tt.want)
			}
			// A validation error must not reach the endpoint: the version probe
			// on "/" is the only request allowed (lastRequest fatals on an empty
			// recorder, so check the recorded list instead).
			for _, req := range fc.requests() {
				if req.Path == addMemoriesPath {
					t.Errorf("validation error reached the endpoint: %s %s", req.Method, req.Path)
				}
			}
		})
	}
}

// TestAddAgenticMemoriesToolSendsInferFalse pins the Python parity: infer
// always rides the body — Python's model_dump(exclude_none=True) emits the
// field's default (False) even when the call omits it.
func TestAddAgenticMemoriesToolSendsInferFalse(t *testing.T) {
	fc := startCluster(t, "3.3.0", map[string]string{
		addMemoriesPath: memoryResponse,
	})
	_, isError := call(t, toolAddAgenticMemoriesHandler, fc.client(t), Config{MemoryContainerID: "c1"}, map[string]any{
		"payload_type": "conversational",
		"messages":     []any{map[string]any{"content": []any{map[string]any{"text": "hi", "type": "text"}}}},
	})
	if isError {
		t.Fatalf("tool error")
	}
	sent := decodeBody(t, fc.lastRequest(t).Body)
	if string(sent["infer"]) != "false" {
		t.Errorf("sent infer = %s; want false (Python always sends it)", sent["infer"])
	}
}

// TestAddAgenticMemoriesToolInferTrue pins that an explicit infer rides the body.
func TestAddAgenticMemoriesToolInferTrue(t *testing.T) {
	fc := startCluster(t, "3.3.0", map[string]string{
		addMemoriesPath: memoryResponse,
	})
	_, isError := call(t, toolAddAgenticMemoriesHandler, fc.client(t), Config{MemoryContainerID: "c1"}, map[string]any{
		"payload_type": "conversational",
		"messages":     []any{map[string]any{"content": []any{map[string]any{"text": "hi", "type": "text"}}}},
		"infer":        true,
	})
	if isError {
		t.Fatalf("tool error")
	}
	sent := decodeBody(t, fc.lastRequest(t).Body)
	if string(sent["infer"]) != "true" {
		t.Errorf("sent infer = %s; want true", sent["infer"])
	}
}

// TestAddAgenticMemoriesToolNilClient pins the nil-client guard.
func TestAddAgenticMemoriesToolNilClient(t *testing.T) {
	text, isError := call(t, toolAddAgenticMemoriesHandler, nil, Config{}, nil)
	if !isError || text != "no cluster client" {
		t.Errorf("text = %q, isError = %v; want no cluster client", text, isError)
	}
}

// TestAddAgenticMemoriesToolDefinition pins the tool-definition shape: name and
// every schema field present.
func TestAddAgenticMemoriesToolDefinition(t *testing.T) {
	tool := toolAddAgenticMemories()
	if tool.Name != ToolNameAddAgenticMemories {
		t.Errorf("tool name = %q; want %q", tool.Name, ToolNameAddAgenticMemories)
	}
	props := tool.InputSchema.Properties
	if props == nil {
		t.Fatal("schema has no properties")
	}
	for _, key := range []string{"payload_type", "messages", "structured_data", "binary_data", "namespace", "metadata", "tags", "infer", "memory_container_id"} {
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

func decodeBody(t *testing.T, body string) map[string]json.RawMessage {
	t.Helper()
	var sent map[string]json.RawMessage
	if err := json.Unmarshal([]byte(body), &sent); err != nil {
		t.Fatalf("sent body %q: %v", body, err)
	}
	return sent
}
