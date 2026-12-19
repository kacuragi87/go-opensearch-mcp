package agenticmemory

import (
	"encoding/json"
	"strings"
	"testing"

	mcp "github.com/mark3labs/mcp-go/mcp"
)

// tcrWithRaw builds a CallToolRequest the way the wire does: the raw envelope
// is preserved AND Arguments is unmarshalled from it, so numbers arrive as
// float64 exactly as production delivers them.
func tcrWithRaw(t *testing.T, raw string) mcp.CallToolRequest {
	t.Helper()
	tcr := mcp.CallToolRequest{}
	if raw != "" {
		tcr.Params.RawArguments = json.RawMessage(raw)
		if err := json.Unmarshal(tcr.Params.RawArguments, &tcr.Params.Arguments); err != nil {
			t.Fatalf("unmarshal args: %v", err)
		}
	}
	return tcr
}

func TestResolveContainerIDArgumentWins(t *testing.T) {
	tcr := tcrWithRaw(t, `{"memory_container_id":"c1"}`)
	id, err := resolveContainerID(tcr, Config{MemoryContainerID: "cfg"})
	if err != nil {
		t.Fatalf("resolveContainerID: %v", err)
	}
	if id != "c1" {
		t.Fatalf("resolveContainerID = %q; want %q", id, "c1")
	}
}

func TestResolveContainerIDFromConfig(t *testing.T) {
	tcr := tcrWithRaw(t, `{}`)
	id, err := resolveContainerID(tcr, Config{MemoryContainerID: "cfg"})
	if err != nil {
		t.Fatalf("resolveContainerID: %v", err)
	}
	if id != "cfg" {
		t.Fatalf("resolveContainerID = %q; want %q", id, "cfg")
	}
}

func TestResolveContainerIDMissing(t *testing.T) {
	tcr := tcrWithRaw(t, `{}`)
	_, err := resolveContainerID(tcr, Config{})
	if err == nil {
		t.Fatal("resolveContainerID returned nil error; want an error naming the settings")
	}
	for _, want := range []string{
		"memory_container_id",
		"tools.agentic_memory.memory_container_id",
		"OPENSEARCH_MEMORY_CONTAINER_ID",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not mention %q", err.Error(), want)
		}
	}
}

func TestRawField(t *testing.T) {
	t.Run("present object", func(t *testing.T) {
		tcr := tcrWithRaw(t, `{"query":{"match_all":{}},"sort":[{"ts":"desc"}]}`)
		raw, ok, err := rawField(tcr, "query")
		if err != nil || !ok {
			t.Fatalf("rawField = (%s, %v, %v); want present, no error", raw, ok, err)
		}
		if string(raw) != `{"match_all":{}}` {
			t.Fatalf("rawField = %s; want exact bytes {\"match_all\":{}}", raw)
		}
	})

	t.Run("present string", func(t *testing.T) {
		tcr := tcrWithRaw(t, `{"type":"sessions"}`)
		raw, ok, err := rawField(tcr, "type")
		if err != nil || !ok {
			t.Fatalf("rawField = (%s, %v, %v); want present, no error", raw, ok, err)
		}
		if string(raw) != `"sessions"` {
			t.Fatalf("rawField = %s; want exact bytes \"sessions\"", raw)
		}
	})

	t.Run("absent", func(t *testing.T) {
		tcr := tcrWithRaw(t, `{"type":"sessions"}`)
		raw, ok, err := rawField(tcr, "query")
		if err != nil || ok || raw != nil {
			t.Fatalf("rawField = (%s, %v, %v); want (nil, false, nil)", raw, ok, err)
		}
	})

	t.Run("null", func(t *testing.T) {
		tcr := tcrWithRaw(t, `{"query":null}`)
		raw, ok, err := rawField(tcr, "query")
		if err != nil || ok || raw != nil {
			t.Fatalf("rawField = (%s, %v, %v); want (nil, false, nil)", raw, ok, err)
		}
	})

	t.Run("malformed envelope", func(t *testing.T) {
		tcr := mcp.CallToolRequest{}
		tcr.Params.RawArguments = json.RawMessage(`{"query":`)
		raw, ok, err := rawField(tcr, "query")
		if err == nil {
			t.Fatalf("rawField = (%s, %v, nil); want a decode error", raw, ok)
		}
	})

	t.Run("no raw envelope", func(t *testing.T) {
		tcr := tcrWithRaw(t, "")
		raw, ok, err := rawField(tcr, "query")
		if err != nil || ok || raw != nil {
			t.Fatalf("rawField = (%s, %v, %v); want (nil, false, nil)", raw, ok, err)
		}
	})
}
