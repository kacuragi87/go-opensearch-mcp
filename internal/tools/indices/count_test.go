package indices

import (
	"strings"
	"testing"
)

func TestCountToolNoIndex(t *testing.T) {
	fc := startCluster(t, 200, "", "")
	fc.setCatExtra("/_count", `{"count":2,"_shards":{"total":1}}`)
	text, isErr := callRaw(t, toolCountHandler, fc.client(t), map[string]any{})
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	if text != `{"count":2,"_shards":{"total":1}}` {
		t.Errorf("text = %q; want the bare response body", text)
	}
	last := fc.lastRequest(t)
	if last.Path != "/_count" || last.Method != "GET" {
		t.Errorf("request = %s %s; want GET /_count", last.Method, last.Path)
	}
}

func TestCountToolWithIndexAndBody(t *testing.T) {
	fc := startCluster(t, 200, "", "")
	fc.setCatExtra("/my-index/_count", `{"count":1}`)
	text, isErr := callRaw(t, toolCountHandler, fc.client(t), map[string]any{
		"index": "my-index",
		"body":  `{"query":{"match_all":{}}}`,
	})
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	if text != `{"count":1}` {
		t.Errorf("text = %q; want the bare response body", text)
	}
	if last := fc.lastRequest(t); last.Path != "/my-index/_count" {
		t.Errorf("path = %q; want /my-index/_count", last.Path)
	}
	if body := fc.body(); !strings.Contains(body, "match_all") {
		t.Errorf("request body = %q; want it to carry the query", body)
	}
}

// TestCountToolBigIntegerBodyByteExact pins Review Focus 3 at the handler level:
// a body carrying an integer above 2^53 must reach the wire byte-exact. The raw
// envelope is the only path that guarantees it — a decoded-map round-trip would
// turn the value into float64 and corrupt it — so this test fails if rawBodyField
// ever regresses to reading GetArguments.
func TestCountToolBigIntegerBodyByteExact(t *testing.T) {
	fc := startCluster(t, 200, "", "")
	fc.setCatExtra("/my-index/_count", `{"count":1}`)
	const bigBody = `{"query":{"term":{"x":{"value":12345678901234567890}}}}`
	_, isErr := callRaw(t, toolCountHandler, fc.client(t), map[string]any{
		"index": "my-index",
		"body":  bigBody,
	})
	if isErr {
		t.Fatalf("unexpected tool error")
	}
	if got := fc.body(); got != bigBody {
		t.Errorf("request body = %q; want byte-exact %q", got, bigBody)
	}
}

func TestCountToolInvalidBody(t *testing.T) {
	fc := startCluster(t, 200, "", "")
	_, isErr := callRaw(t, toolCountHandler, fc.client(t), map[string]any{
		"body": `{oops`,
	})
	if !isErr {
		t.Fatal("expected a tool error for an invalid JSON body")
	}
}

func TestCountToolNilClient(t *testing.T) {
	_, isErr := callRaw(t, toolCountHandler, nil, map[string]any{})
	if !isErr {
		t.Fatal("expected a tool error for a nil client")
	}
}

func TestCountToolVersionGate(t *testing.T) {
	fc := startClusterVersioned(t, "0.9.0")
	text, isErr := callRaw(t, toolCountHandler, fc.client(t), map[string]any{})
	if !isErr {
		t.Fatalf("text = %q; want a tool error", text)
	}
	if !strings.Contains(text, "below the required 1.0.0") {
		t.Errorf("text = %q; want the CheckVersion message", text)
	}
}

func TestExplainTool(t *testing.T) {
	fc := startCluster(t, 200, "", "")
	fc.setCatExtra("/my-index/_explain/1", `{"_index":"my-index","matched":true}`)
	text, isErr := callRaw(t, toolExplainHandler, fc.client(t), map[string]any{
		"index": "my-index",
		"id":    "1",
		"body":  `{"query":{"match_all":{}}}`,
	})
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	if text != `{"_index":"my-index","matched":true}` {
		t.Errorf("text = %q; want the bare response body", text)
	}
	last := fc.lastRequest(t)
	if last.Path != "/my-index/_explain/1" || last.Method != "GET" {
		t.Errorf("request = %s %s; want GET /my-index/_explain/1", last.Method, last.Path)
	}
}

func TestExplainToolMissingId(t *testing.T) {
	fc := startCluster(t, 200, "", "")
	_, isErr := callRaw(t, toolExplainHandler, fc.client(t), map[string]any{
		"index": "my-index",
		"body":  `{"query":{"match_all":{}}}`,
	})
	if !isErr {
		t.Fatal("expected a tool error for a missing id")
	}
}

func TestExplainToolMissingBody(t *testing.T) {
	fc := startCluster(t, 200, "", "")
	_, isErr := callRaw(t, toolExplainHandler, fc.client(t), map[string]any{
		"index": "my-index",
		"id":    "1",
	})
	if !isErr {
		t.Fatal("expected a tool error for a missing body")
	}
}

func TestExplainToolNilClient(t *testing.T) {
	_, isErr := callRaw(t, toolExplainHandler, nil, map[string]any{})
	if !isErr {
		t.Fatal("expected a tool error for a nil client")
	}
}
