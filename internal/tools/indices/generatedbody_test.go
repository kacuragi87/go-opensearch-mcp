package indices

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	mcp "github.com/mark3labs/mcp-go/mcp"
)

// TestJsonBody pins the count/explain body finalizer (Python process_body for
// the non-msearch tools, tool_generator.py:158-164): a string body must be valid
// JSON or fail with the pinned message; empty/whitespace strings and absent
// bodies send nothing; object bodies pass through byte-exact.
func TestJsonBody(t *testing.T) {
	cases := []struct {
		name    string
		raw     string // empty string means "absent"
		want    string // expected output bytes; "" means no body (nil)
		wantErr string // expected error substring; "" means no error
	}{
		{name: "absent", raw: "", want: ""},
		{name: "empty string", raw: `""`, want: ""},
		{name: "whitespace string", raw: `"   "`, want: ""},
		{name: "valid JSON string", raw: `"{\"query\":{\"match_all\":{}}}"`, want: `{"query":{"match_all":{}}}`},
		{name: "object passthrough", raw: `{"query":{"x":1}}`, want: `{"query":{"x":1}}`},
		{name: "invalid JSON string", raw: `"{not json"`, wantErr: "Invalid JSON in body parameter:"},
		// Review Focus 3: the digit run above 2^53 must survive byte-exact.
		{name: "big integer preserved", raw: `"{\"value\":12345678901234567890}"`, want: `{"value":12345678901234567890}`},
		// The error message truncates at 100 code points (Python str(body)[:100]),
		// never mid-UTF-8-rune: a >100-char non-ASCII body keeps whole runes. A
		// 3-byte rune is used because 100 bytes is not a multiple of 3, so a byte
		// slice lands mid-rune while a code-point slice does not.
		{name: "truncation is by code point", raw: "\"" + strings.Repeat("日", 150) + "\"", wantErr: "Invalid JSON in body parameter:"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var raw json.RawMessage
			if tc.raw != "" {
				raw = json.RawMessage(tc.raw)
			}
			got, err := jsonBody(raw, tc.raw != "")
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v; want it to contain %q", err, tc.wantErr)
				}
				// The truncated preview must be valid UTF-8 (no mid-rune cut).
				if !utf8.ValidString(err.Error()) {
					t.Errorf("error message is not valid UTF-8 (mid-rune truncation): %q", err.Error())
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.want == "" {
				if got != nil {
					t.Errorf("body = %q; want nil", got)
				}
				return
			}
			if string(got) != tc.want {
				t.Errorf("body = %q; want %q", got, tc.want)
			}
		})
	}
}

// TestRawBodyField pins the raw-envelope extraction: the wire form (RawArguments
// set) is preferred and keeps object bodies byte-exact; the decoded-map form is
// the in-process fallback. Absent and null bodies report not-present.
func TestRawBodyField(t *testing.T) {
	t.Run("raw envelope object", func(t *testing.T) {
		tcr := callToolRequestWithArgs(t, map[string]any{"body": map[string]any{"query": map[string]any{"x": 1}}})
		raw, present := rawBodyField(tcr)
		if !present {
			t.Fatal("body not present")
		}
		if !strings.Contains(string(raw), `"x":1`) {
			t.Errorf("raw = %s; want the object body", raw)
		}
	})
	t.Run("raw envelope string", func(t *testing.T) {
		tcr := callToolRequestWithArgs(t, map[string]any{"body": `{"query":{"match_all":{}}}`})
		raw, present := rawBodyField(tcr)
		if !present {
			t.Fatal("body not present")
		}
		if string(raw) != `"{\"query\":{\"match_all\":{}}}"` {
			t.Errorf("raw = %s; want the JSON-quoted string form", raw)
		}
	})
	t.Run("absent", func(t *testing.T) {
		tcr := callToolRequestWithArgs(t, map[string]any{"index": "i"})
		if _, present := rawBodyField(tcr); present {
			t.Error("body reported present; want absent")
		}
	})
	t.Run("null", func(t *testing.T) {
		tcr := callToolRequestWithArgs(t, map[string]any{"body": nil})
		if _, present := rawBodyField(tcr); present {
			t.Error("null body reported present; want absent")
		}
	})
	t.Run("decoded map fallback", func(t *testing.T) {
		tcr := callToolRequestWithArgs(t, map[string]any{"body": map[string]any{"query": map[string]any{"x": 1}}})
		tcr.Params.RawArguments = nil // force the map path
		raw, present := rawBodyField(tcr)
		if !present {
			t.Fatal("body not present via map fallback")
		}
		if !strings.Contains(string(raw), `"x":1`) {
			t.Errorf("raw = %s; want the object body", raw)
		}
	})
}

// callToolRequestWithArgs builds a CallToolRequest with both the raw envelope
// and the decoded Arguments, the way the MCP wire delivers them.
func callToolRequestWithArgs(t *testing.T, args map[string]any) mcp.CallToolRequest {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	tcr := mcp.CallToolRequest{}
	tcr.Params.RawArguments = raw
	tcr.Params.Arguments = decoded
	return tcr
}
