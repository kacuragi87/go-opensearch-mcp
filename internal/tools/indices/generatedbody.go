package indices

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	mcp "github.com/mark3labs/mcp-go/mcp"
)

// This file holds the body handling shared by the three generated core tools
// (Count, Explain, Msearch). Python builds them from one tool function whose
// process_body branches on the tool name (tool_generator.py:130-171); the port
// keeps that branch point here so each tool file stays a thin schema+handler.

// rawBodyField extracts the "body" argument from a tool call. The raw envelope
// is preferred (the bodyBytes pattern in core/genericapi.go): mcp-go decodes
// Arguments with plain json.Unmarshal, so a map round-trip turns integers above
// 2^53 into float64 and silently alters them; GetRawArguments preserves the exact
// bytes. The decoded-map path is the fallback for direct in-process handler
// calls. present is false when the argument is absent or null.
func rawBodyField(tcr mcp.CallToolRequest) (raw json.RawMessage, present bool) {
	if envelope, ok := tcr.GetRawArguments().(json.RawMessage); ok && len(envelope) > 0 {
		var env map[string]json.RawMessage
		if err := json.Unmarshal(envelope, &env); err != nil {
			return nil, false
		}
		b, ok := env["body"]
		if !ok || len(b) == 0 || string(b) == "null" {
			return nil, false
		}
		return b, true
	}
	v, ok := tcr.GetArguments()["body"]
	if !ok || v == nil {
		return nil, false
	}
	out, err := json.Marshal(v)
	if err != nil {
		return nil, false
	}
	return out, true
}

// jsonBody finalizes the body for Count and Explain (Python process_body's
// non-msearch string branch, tool_generator.py:158-164): a string body must be
// valid JSON or fail with the pinned message; an empty or whitespace-only string
// and an absent body send nothing; an object body passes through byte-exact.
func jsonBody(raw json.RawMessage, present bool) ([]byte, error) {
	if !present {
		return nil, nil
	}
	if len(raw) > 0 && raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
		if strings.TrimSpace(s) == "" {
			return nil, nil
		}
		if !json.Valid([]byte(s)) {
			// The message is Python's verbatim (tool_generator.py:163),
			// trailing ellipsis included — ST1005 style is waived for it.
			return nil, fmt.Errorf("Invalid JSON in body parameter: %s...", truncateForError(s)) //nolint:staticcheck // pinned parity message
		}
		return []byte(s), nil
	}
	return raw, nil
}

// truncateForError renders the first 100 code points of s for the pinned error
// message, matching Python's str(body)[:100], which slices code points. A byte
// slice (s[:100]) can land mid-UTF-8-rune and emit invalid UTF-8; counting runes
// keeps the diagnostic well-formed.
func truncateForError(s string) string {
	r := []rune(s)
	if len(r) <= 100 {
		return s
	}
	return string(r[:100])
}

// ndjsonBody finalizes the body for Msearch (Python process_body's MsearchTool
// branch, tool_generator.py:144-169). Array input becomes NDJSON — one element
// per line, each ending in \n, elements kept byte-exact. A string that is not a
// JSON array is treated as NDJSON text with a trailing \n ensured. An object
// body passes through unchanged.
func ndjsonBody(raw json.RawMessage, present bool) ([]byte, error) {
	if !present {
		return nil, nil
	}
	if len(raw) > 0 && raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, err
		}
		var arr []json.RawMessage
		if err := json.Unmarshal([]byte(s), &arr); err == nil {
			return toNDJSON(arr), nil
		}
		return ensureTrailingNewline([]byte(s)), nil
	}
	if len(raw) > 0 && raw[0] == '[' {
		var arr []json.RawMessage
		if err := json.Unmarshal(raw, &arr); err != nil {
			return nil, err
		}
		return toNDJSON(arr), nil
	}
	return raw, nil
}

// toNDJSON renders each element of arr as one line ending in \n. Elements are
// written from their raw bytes, so a large integer inside an element survives
// exactly (Review Focus 3); Python's json.dumps per element differs only in
// inter-token whitespace, which NDJSON parsing ignores.
func toNDJSON(arr []json.RawMessage) []byte {
	var b bytes.Buffer
	for _, el := range arr {
		b.Write(el)
		b.WriteByte('\n')
	}
	return b.Bytes()
}

// ensureTrailingNewline appends \n when s does not already end with one, the way
// Python's `body if body.endswith('\n') else body + '\n'` does.
func ensureTrailingNewline(s []byte) []byte {
	if len(s) > 0 && s[len(s)-1] == '\n' {
		return s
	}
	return append(append([]byte{}, s...), '\n')
}
