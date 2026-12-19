package agenticmemory

import (
	"encoding/json"
	"errors"

	mcp "github.com/mark3labs/mcp-go/mcp"
)

// resolveContainerID applies the reference's injection contract: the
// memory_container_id call argument wins when present and non-empty; else the
// configured value fills in; else an error naming the argument and both
// settings.
func resolveContainerID(tcr mcp.CallToolRequest, cfg Config) (string, error) {
	raw, ok, err := rawField(tcr, "memory_container_id")
	if err != nil {
		return "", err
	}
	if ok {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return "", err
		}
		if s != "" {
			return s, nil
		}
	}
	if cfg.MemoryContainerID != "" {
		return cfg.MemoryContainerID, nil
	}
	return "", errors.New("memory_container_id is required: pass it as a tool argument or set tools.agentic_memory.memory_container_id / OPENSEARCH_MEMORY_CONTAINER_ID")
}

// rawField extracts one argument from the raw envelope (the bodyBytes pattern
// from genericapi.go): mcp-go decodes Arguments with plain json.Unmarshal, so
// integers above 2^53 become float64 and a map round-trip would lose their
// literal form; GetRawArguments preserves the exact bytes. (nil, false, nil)
// when the field is absent or null; the decode error when the envelope is
// malformed.
func rawField(tcr mcp.CallToolRequest, name string) (json.RawMessage, bool, error) {
	if raw, ok := tcr.GetRawArguments().(json.RawMessage); ok && len(raw) > 0 {
		var env map[string]json.RawMessage
		if err := json.Unmarshal(raw, &env); err != nil {
			return nil, false, err
		}
		b, ok := env[name]
		if !ok || len(b) == 0 || string(b) == "null" {
			return nil, false, nil
		}
		return b, true, nil
	}
	return nil, false, nil
}

// memoryBody assembles a JSON object from exactly the named fields present in
// the call's raw envelope, byte-exactly per field (rawField keeps literal
// bytes — no float round-trip). Absent or null fields are omitted (Python sends
// only set fields). memory_container_id is the routing ID, never a body field.
func memoryBody(tcr mcp.CallToolRequest, fields ...string) ([]byte, error) {
	b := []byte{'{'}
	sep := ""
	for _, name := range fields {
		raw, ok, err := rawField(tcr, name)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		key, err := json.Marshal(name)
		if err != nil {
			return nil, err
		}
		b = append(b, sep...)
		sep = ","
		b = append(b, key...)
		b = append(b, ':')
		b = append(b, raw...)
	}
	return append(b, '}'), nil
}

// rawFieldOK reports whether the named field is present in the call.
func rawFieldOK(tcr mcp.CallToolRequest, name string) (bool, error) {
	_, ok, err := rawField(tcr, name)
	return ok, err
}

// rawFieldString reads a required string argument from the raw envelope,
// returning a bare error naming the field when it is missing or null.
func rawFieldString(tcr mcp.CallToolRequest, name, missingMsg string) (string, error) {
	raw, ok, err := rawField(tcr, name)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.New(missingMsg)
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", err
	}
	return s, nil
}

// validMemoryTypes is the shared memory-type validator: all four Python
// MemoryType values (sessions, working, long-term, history). Used by Get and
// Update (Task 4) and Delete/Search (Task 5).
var validMemoryTypes = map[string]bool{
	"sessions":  true,
	"working":   true,
	"long-term": true,
	"history":   true,
}

// validUpdateMemoryTypes restricts Update to the three updatable types;
// history is a read-only audit trail and is rejected there.
var validUpdateMemoryTypes = map[string]bool{
	"sessions":  true,
	"working":   true,
	"long-term": true,
}

// messagesItems returns the item schema for a messages array, per the
// reference's MessageItem (params.py): role optional, content required.
// Shared by the AddMemories and Update tools.
func messagesItems() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []string{"content"},
		"properties": map[string]any{
			"role": map[string]any{
				"type":        "string",
				"description": "The role of the entity (e.g., 'user', 'assistant').",
			},
			"content": map[string]any{
				"type":        "array",
				"description": "A list of content items for this message.",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"text": map[string]any{
							"type":        "string",
							"description": "The text content of the message.",
						},
						"type": map[string]any{
							"type":        "string",
							"description": "The type of the content (e.g., 'text').",
						},
					},
				},
			},
		},
	}
}
