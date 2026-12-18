package indices

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
)

// normalizeScientificNotation rewrites float literals that carry an exponent
// (1.0e3 → 1000, 1.234E2 → 123.4) so date/epoch fields do not trip the
// cluster's numeric parsing. Strings and non-exponent numbers are untouched;
// the walk uses json.Decoder.UseNumber so big integers keep their literal form
// instead of losing precision through float64. NaN/inf are not representable
// in JSON and never reach here.
func normalizeScientificNotation(body json.RawMessage) (json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	normalized := plainValue(v)
	out, err := json.Marshal(normalized)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// plainValue mirrors Python's _convert_value/plain_float: floats are rendered
// without exponent and without trailing zeros; everything else passes through.
func plainValue(v any) any {
	switch n := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(n))
		for k, sub := range n {
			out[k] = plainValue(sub)
		}
		return out
	case []any:
		out := make([]any, len(n))
		for i, sub := range n {
			out[i] = plainValue(sub)
		}
		return out
	case json.Number:
		s := n.String()
		if !strings.ContainsAny(s, "eE") {
			return n
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return n
		}
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil
		}
		// Python: format(Decimal(str(v)).normalize(), 'f'), strip trailing
		// zeros; int form when there is no fractional part.
		s = strconv.FormatFloat(f, 'f', -1, 64)
		if !strings.Contains(s, ".") {
			return json.Number(s)
		}
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
		if s == "" || s == "-" {
			s = "0"
		}
		return json.Number(s)
	default:
		return v
	}
}

// validateJSONString mirrors Python's validate_json_string: a concise error
// naming the parse failure, line and column, so the model gets an actionable
// message before any API call.
func validateJSONString(value string) error {
	var v any
	if err := json.Unmarshal([]byte(value), &v); err != nil {
		// json.SyntaxError carries Offset; derive line/col from it.
		var synErr *json.SyntaxError
		if errors.As(err, &synErr) {
			off := int(synErr.Offset)
			line := int(bytes.Count([]byte(value[:off]), []byte("\n"))) + 1
			col := off - strings.LastIndexByte(value[:off], '\n')
			return &jsonSyntaxError{msg: synErr.Error(), line: line, col: col}
		}
		return &jsonSyntaxError{msg: err.Error(), line: 1, col: 1}
	}
	return nil
}

// jsonSyntaxError carries the message/line/col shape of Python's
// json.JSONDecodeError so the tool error text matches the reference.
type jsonSyntaxError struct {
	msg  string
	line int
	col  int
}

func (e *jsonSyntaxError) Error() string {
	return "query is not valid JSON: " + e.msg + " (line " + strconv.Itoa(e.line) + ", col " + strconv.Itoa(e.col) + ")"
}
