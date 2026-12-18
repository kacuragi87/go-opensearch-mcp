// Package format holds the output helpers shared by tool domains, moved out
// of indices so every domain ports the same Python rendering.
package format

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// FormatJSON renders v the way Python's format_json does:
// json.dumps(v, separators=(',', ':'), ensure_ascii=False) — compact, and
// the characters Go would HTML-escape by default preserved.
func FormatJSON(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return string(bytes.TrimSuffix(buf.Bytes(), []byte("\n"))), nil
}

// CatCell renders one cat JSON value as a table cell. Numbers are formatted
// without exponent or trailing-zero noise (Python str() on the decoded value).
// Booleans render as Python's str() (True/False).
func CatCell(v any, missing string) string {
	if v == nil {
		return missing
	}
	switch n := v.(type) {
	case string:
		return n
	case float64:
		return strconv.FormatFloat(n, 'f', -1, 64)
	case json.Number:
		return n.String()
	case bool:
		if n {
			return "True" // Python str(True)
		}
		return "False"
	default:
		return missing
	}
}

// PipeTable renders rows as a pipe-separated table: header line, then one line
// per row. Values are already stringified by the caller.
func PipeTable(cells [][]string, columns []string) string {
	var b strings.Builder
	b.WriteString(strings.Join(columns, " | ") + "\n")
	for _, row := range cells {
		b.WriteString(strings.Join(row, " | ") + "\n")
	}
	return b.String()
}

// ToolError wraps err with the operation prefix Python's log_tool_error emits:
// "Error <operation>: <exception>". The operation names the action the tool was
// attempting ("searching index", "creating query set") so the agent can locate
// the failure. Returns the message string ready for mcp.NewToolResultError.
func ToolError(operation string, err error) string {
	if err == nil {
		return ""
	}
	if operation == "" {
		return "Error: " + err.Error()
	}
	return "Error " + operation + ": " + err.Error()
}
