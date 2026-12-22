package indices

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestNdjsonBody pins the msearch body finalizer (Python process_body's
// MsearchTool branch, tool_generator.py:144-169): a JSON-array string becomes
// NDJSON (one element per line, trailing \n); a non-array string is NDJSON text
// with a trailing \n ensured; an array object becomes NDJSON; an object body
// passes through unchanged.
func TestNdjsonBody(t *testing.T) {
	cases := []struct {
		name     string
		isString bool   // true: body arrives as a JSON string; false: as an object/array
		value    string // the decoded body value (a string's content, or an object/array literal)
		want     string
	}{
		{
			name: "JSON array string to NDJSON", isString: true,
			value: `[{"index":{"_index":"i"}},{"query":{"match_all":{}}}]`,
			want:  "{\"index\":{\"_index\":\"i\"}}\n{\"query\":{\"match_all\":{}}}\n",
		},
		{
			name: "NDJSON string already terminated", isString: true,
			value: "{\"a\":1}\n{\"b\":2}\n",
			want:  "{\"a\":1}\n{\"b\":2}\n",
		},
		{
			name: "NDJSON string missing newline", isString: true,
			value: "{\"a\":1}\n{\"b\":2}",
			want:  "{\"a\":1}\n{\"b\":2}\n",
		},
		{
			name: "JSON object string is NDJSON text", isString: true,
			value: "{\"a\":1}",
			want:  "{\"a\":1}\n",
		},
		{
			name: "array object to NDJSON", isString: false,
			value: `[{"index":{"_index":"i"}},{"query":{"match_all":{}}}]`,
			want:  "{\"index\":{\"_index\":\"i\"}}\n{\"query\":{\"match_all\":{}}}\n",
		},
		{
			name: "object passthrough", isString: false,
			value: `{"query":{"match_all":{}}}`,
			want:  `{"query":{"match_all":{}}}`,
		},
		// Review Focus 3: the digit run above 2^53 survives byte-exact inside an
		// array element.
		{
			name: "big integer preserved in element", isString: true,
			value: `[{"value":12345678901234567890}]`,
			want:  "{\"value\":12345678901234567890}\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Build the envelope exactly as rawBodyField would see it on the wire:
			// a string body is a JSON-encoded string (so its \n are escapes, not
			// literal newlines); an object/array body is the literal bytes.
			var encoded []byte
			if tc.isString {
				var err error
				encoded, err = json.Marshal(tc.value)
				if err != nil {
					t.Fatalf("marshal string: %v", err)
				}
			} else {
				encoded = []byte(tc.value)
			}
			got, err := ndjsonBody(encoded, true)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if string(got) != tc.want {
				t.Errorf("body = %q; want %q", got, tc.want)
			}
		})
	}
}

func TestMsearchToolNoIndexArrayBody(t *testing.T) {
	fc := startCluster(t, 200, "", "")
	fc.setCatExtra("/_msearch", `[{"response":{}},{"response":{}}]`)
	text, isErr := callRaw(t, toolMsearchHandler, fc.client(t), map[string]any{
		"body": []any{
			map[string]any{"index": map[string]any{"_index": "i"}},
			map[string]any{"query": map[string]any{"match_all": map[string]any{}}},
		},
	})
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	if text != `[{"response":{}},{"response":{}}]` {
		t.Errorf("text = %q; want the bare response body", text)
	}
	last := fc.lastRequest(t)
	if last.Path != "/_msearch" || last.Method != "GET" {
		t.Errorf("request = %s %s; want GET /_msearch", last.Method, last.Path)
	}
	want := "{\"index\":{\"_index\":\"i\"}}\n{\"query\":{\"match_all\":{}}}\n"
	if body := fc.body(); body != want {
		t.Errorf("request body = %q; want NDJSON %q", body, want)
	}
}

func TestMsearchToolWithIndex(t *testing.T) {
	fc := startCluster(t, 200, "", "")
	fc.setCatExtra("/my-index/_msearch", `[{"response":{}}]`)
	_, isErr := callRaw(t, toolMsearchHandler, fc.client(t), map[string]any{
		"index": "my-index",
		"body":  "{\"query\":{\"match_all\":{}}}\n",
	})
	if isErr {
		t.Fatalf("unexpected tool error")
	}
	if last := fc.lastRequest(t); last.Path != "/my-index/_msearch" {
		t.Errorf("path = %q; want /my-index/_msearch", last.Path)
	}
}

// TestMsearchToolBigIntegerBodyByteExact pins Review Focus 3 at the handler
// level for the NDJSON path: a big integer inside an array element must survive
// byte-exact through rawBodyField → ndjsonBody → the wire.
func TestMsearchToolBigIntegerBodyByteExact(t *testing.T) {
	fc := startCluster(t, 200, "", "")
	fc.setCatExtra("/_msearch", `[{"response":{}}]`)
	_, isErr := callRaw(t, toolMsearchHandler, fc.client(t), map[string]any{
		"body": []any{map[string]any{"value": json.Number("12345678901234567890")}},
	})
	if isErr {
		t.Fatalf("unexpected tool error")
	}
	want := "{\"value\":12345678901234567890}\n"
	if got := fc.body(); got != want {
		t.Errorf("request body = %q; want byte-exact NDJSON %q", got, want)
	}
}

func TestMsearchToolMissingBody(t *testing.T) {
	fc := startCluster(t, 200, "", "")
	_, isErr := callRaw(t, toolMsearchHandler, fc.client(t), map[string]any{})
	if !isErr {
		t.Fatal("expected a tool error for a missing body")
	}
}

func TestMsearchToolNilClient(t *testing.T) {
	_, isErr := callRaw(t, toolMsearchHandler, nil, map[string]any{})
	if !isErr {
		t.Fatal("expected a tool error for a nil client")
	}
}

func TestMsearchToolVersionGate(t *testing.T) {
	fc := startClusterVersioned(t, "0.9.0")
	text, isErr := callRaw(t, toolMsearchHandler, fc.client(t), map[string]any{
		"body": "[]",
	})
	if !isErr {
		t.Fatalf("text = %q; want a tool error", text)
	}
	if !strings.Contains(text, "below the required 1.0.0") {
		t.Errorf("text = %q; want the CheckVersion message", text)
	}
}
