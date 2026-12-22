package search

import (
	"encoding/json"
	"testing"

	mcp "github.com/mark3labs/mcp-go/mcp"
)

// TestQueryBodyBytes covers the query_body extraction helper: string form,
// object form, absent (default match_all), and invalid JSON.
func TestQueryBodyBytes(t *testing.T) {
	t.Run("null query_body returns default match_all", func(t *testing.T) {
		// LLMs emit explicit null for omitted optional params; Python treats
		// None as absent (helper.py:502), so null must yield the default.
		tcr := newCallToolRequest(t, map[string]any{"query_body": nil})
		got, err := queryBodyBytes(tcr)
		if err != nil {
			t.Fatalf("queryBodyBytes: %v", err)
		}
		if string(got) != `{"query":{"match_all":{}}}` {
			t.Errorf("got = %q; want the match_all default", got)
		}
	})

	t.Run("absent returns default match_all", func(t *testing.T) {
		tcr := newCallToolRequest(t, nil)
		got, err := queryBodyBytes(tcr)
		if err != nil {
			t.Fatalf("queryBodyBytes: %v", err)
		}
		if string(got) != `{"query":{"match_all":{}}}` {
			t.Errorf("got = %q; want the match_all default", got)
		}
	})

	t.Run("string form", func(t *testing.T) {
		tcr := newCallToolRequest(t, map[string]any{
			"query_body": `{"query":{"match":{"name":"x"}}}`,
		})
		got, err := queryBodyBytes(tcr)
		if err != nil {
			t.Fatalf("queryBodyBytes: %v", err)
		}
		if string(got) != `{"query":{"match":{"name":"x"}}}` {
			t.Errorf("got = %q; want the string body", got)
		}
	})

	t.Run("object form", func(t *testing.T) {
		tcr := newCallToolRequest(t, map[string]any{
			"query_body": map[string]any{"query": map[string]any{"match": map[string]any{"name": "x"}}},
		})
		got, err := queryBodyBytes(tcr)
		if err != nil {
			t.Fatalf("queryBodyBytes: %v", err)
		}
		if string(got) != `{"query":{"match":{"name":"x"}}}` {
			t.Errorf("got = %q; want the object body", got)
		}
	})

	t.Run("invalid JSON string errors", func(t *testing.T) {
		tcr := newCallToolRequest(t, map[string]any{
			"query_body": `{invalid}`,
		})
		_, err := queryBodyBytes(tcr)
		if err == nil {
			t.Error("expected error for invalid JSON")
		}
	})

	// The fallback path (no raw envelope) must treat a nil query_body as absent,
	// returning the match_all default. This catches mutations of the
	// !ok || v == nil guard (AND instead of OR would skip the default for a nil
	// value present in the map).
	t.Run("fallback nil query_body returns default", func(t *testing.T) {
		tcr := mcp.CallToolRequest{}
		tcr.Params.Arguments = map[string]any{"query_body": nil}
		// No RawArguments — forces the fallback (map) path.
		got, err := queryBodyBytes(tcr)
		if err != nil {
			t.Fatalf("queryBodyBytes: %v", err)
		}
		if string(got) != `{"query":{"match_all":{}}}` {
			t.Errorf("got = %q; want the match_all default for nil query_body in the fallback path", got)
		}
	})
}

// newCallToolRequest builds a CallToolRequest with the given arguments, using
// both the map and the raw-JSON path so the helper exercises both branches.
func newCallToolRequest(t *testing.T, args map[string]any) mcp.CallToolRequest {
	t.Helper()
	tcr := mcp.CallToolRequest{}
	if args != nil {
		tcr.Params.Arguments = args
		// Also set the raw arguments so the raw path is exercised.
		raw, err := json.Marshal(args)
		if err != nil {
			t.Fatalf("marshal args: %v", err)
		}
		tcr.Params.RawArguments = raw
	}
	return tcr
}
