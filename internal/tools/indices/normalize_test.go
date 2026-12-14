package indices

import (
	"encoding/json"
	"testing"
)

func TestNormalizeScientificNotation(t *testing.T) {
	in := `{"a":1.0e3,"b":{"c":1735689600123456789},"s":"1.0e3","d":1.234E2}`
	out, err := normalizeScientificNotation(json.RawMessage(in))
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	// a: 1.0e3 → 1000 (no exponent, no trailing zeros)
	// b.c: big int untouched (UseNumber keeps it a literal)
	// s: string untouched
	// d: 1.234E2 → 123.4
	// Go's json.Marshal sorts map keys alphabetically; the cluster parses the
	// body regardless of key order, so this is acceptable (Python preserves
	// dict order, but order carries no meaning in a search body).
	want := `{"a":1000,"b":{"c":1735689600123456789},"d":123.4,"s":"1.0e3"}`
	if string(out) != want {
		t.Errorf("out = %s; want %s", out, want)
	}
}

func TestNormalizeScientificNotationNoExponent(t *testing.T) {
	in := `{"a":1.5,"b":[2.0e0,3]}`
	out, err := normalizeScientificNotation(json.RawMessage(in))
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	// 2.0e0 → 2 (integer form, Python plain_float returns int when no fraction)
	want := `{"a":1.5,"b":[2,3]}`
	if string(out) != want {
		t.Errorf("out = %s; want %s", out, want)
	}
}
