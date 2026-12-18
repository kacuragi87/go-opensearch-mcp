package indices

import (
	"bytes"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
)

// hitsToCSV ports Python's convert_search_results_to_csv: aggregations-only →
// compact JSON; hits-only → CSV; both → "SEARCH HITS:\n<csv>\n\nAGGREGATIONS:
// \n<json>"; empty → "No search results to convert".
func hitsToCSV(result any) string {
	m, ok := result.(map[string]any)
	if !ok || len(m) == 0 {
		return "No search results to convert"
	}

	hitsMap, hasHits := m["hits"].(map[string]any)
	hits, hasHitList := hitsMap["hits"].([]any)
	hasHits = hasHits && hasHitList && len(hits) > 0

	aggregations, hasAggregations := m["aggregations"]
	_ = aggregations

	if hasAggregations && !hasHits {
		return compactJSON(aggregations)
	}
	if hasHits && !hasAggregations {
		return hitsCSV(hits)
	}
	if hasHits && hasAggregations {
		return "SEARCH HITS:\n" + hitsCSV(hits) + "\n\nAGGREGATIONS:\n" + compactJSON(aggregations)
	}
	return "No search results to convert"
}

// hitsCSV renders the hit list as CSV: header is the sorted union of flattened
// _source fields plus _index/_id/_score; rows carry metadata and flattened
// source. Nested objects flatten to dotted columns; arrays of objects flatten
// their first element into dotted columns and keep the whole array as compact
// JSON in its own column.
func hitsCSV(hits []any) string {
	if len(hits) == 0 {
		return "No documents found in search results"
	}

	fields := map[string]bool{"_index": true, "_id": true, "_score": true}
	for _, h := range hits {
		hit, ok := h.(map[string]any)
		if !ok {
			continue
		}
		if src, ok := hit["_source"].(map[string]any); ok {
			flattenFields(src, fields, "")
		}
	}
	names := make([]string, 0, len(fields))
	for f := range fields {
		names = append(names, f)
	}
	sort.Strings(names)

	var b strings.Builder
	b.WriteString(strings.Join(names, ",") + "\n")
	for _, h := range hits {
		hit, ok := h.(map[string]any)
		if !ok {
			continue
		}
		row := map[string]string{
			"_index": stringOf(hit["_index"]),
			"_id":    stringOf(hit["_id"]),
			"_score": stringOf(hit["_score"]),
		}
		if src, ok := hit["_source"].(map[string]any); ok {
			flattenObject(src, row, "")
		}
		for i, name := range names {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString(csvField(row[name]))
		}
		b.WriteString("\n")
	}
	return strings.TrimSuffix(b.String(), "\n") + "\n"
}

// flattenFields collects the dotted column names of a nested object, mirroring
// Python's _flatten_fields: dicts recurse with a dotted prefix; arrays of
// objects flatten their first element and also keep the array field itself.
func flattenFields(obj map[string]any, fields map[string]bool, prefix string) {
	for key, value := range obj {
		name := key
		if prefix != "" {
			name = prefix + "." + key
		}
		switch v := value.(type) {
		case map[string]any:
			flattenFields(v, fields, name)
		case []any:
			if len(v) > 0 {
				if first, ok := v[0].(map[string]any); ok {
					flattenFields(first, fields, name)
				}
			}
			fields[name] = true
		default:
			fields[name] = true
		}
	}
}

// flattenObject fills the row map with dotted columns, mirroring Python's
// _flatten_object: dicts recurse; arrays become compact JSON in their own
// column (arrays of objects also flatten the first element); scalars become
// their string form (None → "").
func flattenObject(obj map[string]any, row map[string]string, prefix string) {
	for key, value := range obj {
		name := key
		if prefix != "" {
			name = prefix + "." + key
		}
		switch v := value.(type) {
		case map[string]any:
			flattenObject(v, row, name)
		case []any:
			if len(v) > 0 {
				if first, ok := v[0].(map[string]any); ok {
					flattenObject(first, row, name)
				}
			}
			row[name] = compactJSON(v)
		case nil:
			row[name] = ""
		default:
			row[name] = stringOf(v)
		}
	}
}

// compactJSON renders v the way Python's json.dumps(separators=(',',':'),
// ensure_ascii=False) does: compact, HTML-unsafe characters preserved.
func compactJSON(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return ""
	}
	return strings.TrimSuffix(buf.String(), "\n")
}

// csvField quotes a CSV field the way Go's encoding/csv does: quote when the
// value contains a comma, quote, newline, or carriage return.
func csvField(s string) string {
	if strings.ContainsAny(s, ",\"\n\r") {
		return "\"" + strings.ReplaceAll(s, "\"", "\"\"") + "\""
	}
	return s
}

// stringOf renders a scalar as the string Python's str() would produce.
func stringOf(v any) string {
	switch n := v.(type) {
	case nil:
		return "None" // Python str(None)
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
		return "False" // Python str(False)
	default:
		return compactJSON(v)
	}
}
