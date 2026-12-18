package search

import (
	"encoding/json"
	"errors"

	mcp "github.com/mark3labs/mcp-go/mcp"
)

// queryBodyBytes extracts query_body from the request arguments. The argument is
// either a JSON string (validated first) or an object. The raw envelope is
// preferred: mcp-go decodes Arguments with plain json.Unmarshal, so a map
// round-trip turns integers above 2^53 into float64 and silently alters
// epoch-millis queries; GetRawArguments preserves the exact bytes. The map path
// is the fallback for direct in-process handler calls.
//
// When query_body is absent, returns the default match_all body.
func queryBodyBytes(tcr mcp.CallToolRequest) (json.RawMessage, error) {
	if raw, ok := tcr.GetRawArguments().(json.RawMessage); ok && len(raw) > 0 {
		var env map[string]json.RawMessage
		if err := json.Unmarshal(raw, &env); err != nil {
			return nil, err
		}
		q, ok := env["query_body"]
		if !ok || len(q) == 0 || string(q) == "null" {
			// Default: match_all. Python treats None as absent (helper.py:502).
			return json.RawMessage(`{"query":{"match_all":{}}}`), nil
		}
		if len(q) > 0 && q[0] == '"' {
			// String form: validate the decoded value before use.
			var s string
			if err := json.Unmarshal(q, &s); err != nil {
				return nil, err
			}
			var v any
			if err := json.Unmarshal([]byte(s), &v); err != nil {
				return nil, errors.New("query_body is not valid JSON")
			}
			return json.RawMessage(s), nil
		}
		// Object form: byte-exact, no float round-trip.
		return q, nil
	}

	args := tcr.GetArguments()
	v, ok := args["query_body"]
	if !ok || v == nil {
		// Default: match_all. Python treats None as absent (helper.py:502).
		return json.RawMessage(`{"query":{"match_all":{}}}`), nil
	}
	switch q := v.(type) {
	case string:
		var dummy any
		if err := json.Unmarshal([]byte(q), &dummy); err != nil {
			return nil, errors.New("query_body is not valid JSON")
		}
		return json.RawMessage(q), nil
	default:
		out, err := json.Marshal(q)
		if err != nil {
			return nil, err
		}
		return out, nil
	}
}
