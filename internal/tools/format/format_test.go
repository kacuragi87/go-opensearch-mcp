package format

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestFormatJSON(t *testing.T) {
	got, err := FormatJSON([]string{"a", "b"})
	if err != nil {
		t.Fatalf("FormatJSON: %v", err)
	}
	want := `["a","b"]`
	if got != want {
		t.Errorf("FormatJSON = %q; want %q", got, want)
	}

	// Compact separators and no trailing newline: the Python format_json
	// contract (separators=(',', ':'), compact).
	m := map[string]int{"a": 1}
	got, err = FormatJSON(m)
	if err != nil {
		t.Fatalf("FormatJSON: %v", err)
	}
	want = `{"a":1}`
	if got != want {
		t.Errorf("FormatJSON = %q; want %q", got, want)
	}

	// HTML characters must not be escaped (ensure_ascii=False parity).
	got, err = FormatJSON("<tag & \"quotes\">")
	if err != nil {
		t.Fatalf("FormatJSON: %v", err)
	}
	want = `"<tag & \"quotes\">"`
	if got != want {
		t.Errorf("FormatJSON = %q; want %q (unescaped)", got, want)
	}
}

func TestCatCell(t *testing.T) {
	cases := []struct {
		name    string
		value   any
		missing string
		want    string
	}{
		{"string", "hello", "N/A", "hello"},
		{"float", 2.5, "N/A", "2.5"},
		{"float large", 1234567890.0, "N/A", "1234567890"},
		{"json.Number", json.Number("42"), "N/A", "42"},
		{"nil uses missing", nil, "N/A", "N/A"},
		{"nil empty missing", nil, "", ""},
		{"bool true", true, "N/A", "True"},
		{"bool false", false, "N/A", "False"},
		{"slice uses missing", []string{"x"}, "N/A", "N/A"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CatCell(tc.value, tc.missing); got != tc.want {
				t.Errorf("CatCell(%v, %q) = %q; want %q", tc.value, tc.missing, got, tc.want)
			}
		})
	}
}

func TestPipeTable(t *testing.T) {
	cells := [][]string{
		{"a", "1"},
		{"b", "2"},
	}
	got := PipeTable(cells, []string{"col1", "col2"})
	want := "col1 | col2\na | 1\nb | 2\n"
	if got != want {
		t.Errorf("PipeTable = %q; want %q", got, want)
	}
}

func TestToolError(t *testing.T) {
	cases := []struct {
		name      string
		operation string
		err       error
		want      string
	}{
		{"nil err", "searching", nil, ""},
		{"empty operation", "", errors.New("boom"), "Error: boom"},
		{"with operation", "searching index", errors.New("boom"), "Error searching index: boom"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ToolError(tc.operation, tc.err); got != tc.want {
				t.Errorf("ToolError(%q, %v) = %q; want %q", tc.operation, tc.err, got, tc.want)
			}
		})
	}
}
