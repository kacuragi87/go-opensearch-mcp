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
