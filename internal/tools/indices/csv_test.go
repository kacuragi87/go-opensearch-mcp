package indices

import (
	"encoding/json"
	"testing"
)

func TestHitsToCSVNestedSource(t *testing.T) {
	result := map[string]any{
		"hits": map[string]any{
			"hits": []any{
				map[string]any{
					"_index": "my-index",
					"_id":    "1",
					"_score": 1.5,
					"_source": map[string]any{
						"title": "hello",
						"user":  map[string]any{"name": "bob", "age": 30},
					},
				},
			},
		},
	}
	got := hitsToCSV(result)
	// Header: sorted union of flattened _source fields + _index, _id, _score.
	// sorted() puts user.age before user.name (lexical). _score is a float →
	// str(1.5) = "1.5".
	want := "_id,_index,_score,title,user.age,user.name\n" +
		`1,my-index,1.5,hello,30,bob` + "\n"
	if got != want {
		t.Errorf("got = %q; want %q", got, want)
	}
}

func TestHitsToCSVArrayOfObjects(t *testing.T) {
	result := map[string]any{
		"hits": map[string]any{
			"hits": []any{
				map[string]any{
					"_index": "i", "_id": "1", "_score": 1.0,
					"_source": map[string]any{
						"tags": []any{
							map[string]any{"name": "a", "val": 1},
						},
					},
				},
			},
		},
	}
	got := hitsToCSV(result)
	// Array-of-objects: first object flattened into dotted columns + whole
	// array kept as compact JSON in its own column. Inside a CSV field the
	// quotes are doubled ("" for "), so the tags cell reads
	// "[{""name"":""a"",""val"":1}]".
	if !contains(got, "tags.name") || !contains(got, "tags.val") {
		t.Errorf("got = %q; want dotted columns for array elements", got)
	}
	if !contains(got, `[{""name"":""a"",""val"":1}]`) {
		t.Errorf("got = %q; want the whole array as CSV-escaped JSON in the tags column", got)
	}
}

// TestHitsToCVSEmptyArrayInSource pins that an empty array in _source does not
// panic. The flatten functions guard with len(v) > 0 before indexing v[0]; a
// mutation of that guard (>= 0 or <= 0) would index an empty slice and panic.
func TestHitsToCVSEmptyArrayInSource(t *testing.T) {
	result := map[string]any{
		"hits": map[string]any{
			"hits": []any{
				map[string]any{
					"_index": "i", "_id": "1", "_score": 1.0,
					"_source": map[string]any{
						"tags": []any{}, // empty array
					},
				},
			},
		},
	}
	// Must not panic; the empty array renders as compact JSON "[]" in its column.
	got := hitsToCSV(result)
	if !contains(got, "tags") {
		t.Errorf("got = %q; want a tags column for the empty array", got)
	}
	if !contains(got, "[]") {
		t.Errorf("got = %q; want the empty array as [] in the tags column", got)
	}
}

func TestHitsToCAggregationsOnly(t *testing.T) {
	result := map[string]any{
		"aggregations": map[string]any{"terms": map[string]any{"buckets": []any{}}},
	}
	got := hitsToCSV(result)
	want := `{"terms":{"buckets":[]}}`
	if got != want {
		t.Errorf("got = %q; want %q", got, want)
	}
}

func TestHitsToCEmpty(t *testing.T) {
	got := hitsToCSV(map[string]any{})
	want := "No search results to convert"
	if got != want {
		t.Errorf("got = %q; want %q", got, want)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}
func TestHitsToCGBigIntInAggregations(t *testing.T) {
	// A large epoch-millis value in aggregations must print exactly, not via
	// float64 rounding. UseNumber in the decoder keeps it a json.Number.
	result := map[string]any{
		"aggregations": map[string]any{
			"max_ts": map[string]any{"value": json.Number("1735689600123456789")},
		},
	}
	got := hitsToCSV(result)
	want := `{"max_ts":{"value":1735689600123456789}}`
	if got != want {
		t.Errorf("got = %q; want %q", got, want)
	}
}

// TestHitsToCSVBothHitsAndAggregations pins the branch where the result carries
// both hits and aggregations: the output is "SEARCH HITS:\n<csv>\n\nAGGREGATIONS:
// \n<json>", not just one of the two. This catches the mutations of the
// hasHits/hasAggregations combination logic (&& vs ||).
func TestHitsToCSVBothHitsAndAggregations(t *testing.T) {
	result := map[string]any{
		"hits": map[string]any{
			"hits": []any{
				map[string]any{"_index": "i", "_id": "1", "_score": 1.0, "_source": map[string]any{"title": "x"}},
			},
		},
		"aggregations": map[string]any{"terms": map[string]any{"buckets": []any{}}},
	}
	got := hitsToCSV(result)
	if !contains(got, "SEARCH HITS:") || !contains(got, "AGGREGATIONS:") {
		t.Errorf("got = %q; want both SEARCH HITS: and AGGREGATIONS: sections", got)
	}
	if !contains(got, "title") {
		t.Errorf("got = %q; want the hit's title column", got)
	}
	if !contains(got, `{"terms":{"buckets":[]}}`) {
		t.Errorf("got = %q; want the aggregations JSON", got)
	}
}

// TestHitsToCVSEmptyHitsList pins that an empty hits list (hits: []) is treated
// as no hits, not as a hit with no fields. This catches the mutations of the
// len(hits) > 0 check (>= 0, or the && vs || reassociation).
func TestHitsToCVSEmptyHitsList(t *testing.T) {
	// Empty hits list + aggregations: aggregations-only path (no hits to render).
	result := map[string]any{
		"hits":         map[string]any{"hits": []any{}},
		"aggregations": map[string]any{"terms": map[string]any{"buckets": []any{}}},
	}
	got := hitsToCSV(result)
	want := `{"terms":{"buckets":[]}}`
	if got != want {
		t.Errorf("got = %q; want %q (empty hits list must not trigger the hits path)", got, want)
	}

	// Empty hits list alone: no hits, no aggregations → "No search results".
	result2 := map[string]any{"hits": map[string]any{"hits": []any{}}}
	got2 := hitsToCSV(result2)
	if got2 != "No search results to convert" {
		t.Errorf("got = %q; want \"No search results to convert\"", got2)
	}
}

// TestHitsToCSVFloatScorePrecision pins that a float _score renders the way
// the port implements: minimal digits (strconv precision -1), not a fixed
// decimal count. This catches the mutation of FormatFloat's precision argument
// (-1 vs +1): +1 rounds 1.25 to "1.2" and renders 1.0 as "1.0".
func TestHitsToCSVFloatScorePrecision(t *testing.T) {
	// A score with multiple decimals (1.25) must keep all digits, not round to
	// one decimal place. With precision -1 it renders "1.25"; with +1 it would
	// render "1.2".
	result := map[string]any{
		"hits": map[string]any{
			"hits": []any{
				map[string]any{"_index": "i", "_id": "1", "_score": 1.25, "_source": map[string]any{"a": 1}},
			},
		},
	}
	got := hitsToCSV(result)
	if !contains(got, "1.25") {
		t.Errorf("got = %q; want the _score cell to render as \"1.25\", not \"1.2\" or \"1.3\"", got)
	}
}
