package e2e

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

// bulkChunkSize is the number of documents per _bulk request. 44k docs (~13MB)
// in one request risks hitting proxy or server body limits; 5000 keeps each
// request well under any reasonable threshold.
const bulkChunkSize = 5000

// devMapping is the index mapping for the dev test index, matching the manual
// load of the registry CSV: keyword fields for exact matches, text for
// full-text search, date for timestamps.
var devMapping = []byte(`{
  "settings": {"number_of_shards": 1, "number_of_replicas": 0},
  "mappings": {"properties": {
    "name": {"type": "keyword"},
    "title": {"type": "text", "fields": {"keyword": {"type": "keyword", "ignore_above": 256}}},
    "description": {"type": "text"},
    "version": {"type": "keyword"},
    "status": {"type": "keyword"},
    "published_at": {"type": "date"},
    "updated_at": {"type": "date"},
    "remote_types": {"type": "keyword"},
    "remote_urls": {"type": "text", "fields": {"keyword": {"type": "keyword", "ignore_above": 256}}},
    "package_registries": {"type": "keyword"},
    "repository_url": {"type": "keyword"},
    "first_seen_by_tanod": {"type": "date"}
  }}
}`)

// seedDevIndex creates the dev test index from a registry CSV and returns the
// number of documents seeded. It is idempotent: an existing dev index is
// deleted first (404 is ignored), so re-runs do not fail.
//
// The seeding is test infrastructure, not production code: it talks to the
// cluster with net/http directly, no SDK client.
func seedDevIndex(t *testing.T, url, csvPath string) int {
	t.Helper()

	docs, err := readRegistryCSV(csvPath)
	if err != nil {
		t.Fatalf("read fixture %s: %v", csvPath, err)
	}

	client := &http.Client{}

	// 1. DELETE /dev — ignore 404 (index does not exist yet on a fresh cluster).
	resp, err := client.Do(mustRequest(http.MethodDelete, url+"/dev", nil))
	if err != nil {
		t.Fatalf("DELETE /dev: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNotFound {
		t.Fatalf("DELETE /dev: status %d", resp.StatusCode)
	}

	// 2. PUT /dev with the mapping.
	resp, err = client.Do(mustRequest(http.MethodPut, url+"/dev", bytes.NewReader(devMapping)))
	if err != nil {
		t.Fatalf("PUT /dev: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT /dev: status %d", resp.StatusCode)
	}

	// 3. POST /_bulk in chunks.
	for i := 0; i < len(docs); i += bulkChunkSize {
		end := i + bulkChunkSize
		if end > len(docs) {
			end = len(docs)
		}
		body := bulkBody(docs[i:end])
		resp, err = client.Do(mustRequest(http.MethodPost, url+"/_bulk", bytes.NewReader(body)))
		if err != nil {
			t.Fatalf("POST /_bulk (chunk %d): %v", i/bulkChunkSize, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("POST /_bulk (chunk %d): status %d", i/bulkChunkSize, resp.StatusCode)
		}
	}

	// 4. POST /dev/_refresh so the docs are searchable.
	resp, err = client.Do(mustRequest(http.MethodPost, url+"/dev/_refresh", nil))
	if err != nil {
		t.Fatalf("POST /dev/_refresh: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /dev/_refresh: status %d", resp.StatusCode)
	}

	return len(docs)
}

// readRegistryCSV parses the registry CSV into a slice of documents, one per
// row, with empty fields dropped (matching the manual load). The first row is
// the header.
func readRegistryCSV(path string) ([]map[string]any, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	r := csv.NewReader(f)
	r.FieldsPerRecord = -1 // the fixture may have trailing empty fields
	headers, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}

	docs := make([]map[string]any, 0, 1024)
	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read row: %w", err)
		}
		doc := make(map[string]any, len(headers))
		for i, h := range headers {
			if i < len(row) && row[i] != "" {
				doc[h] = row[i]
			}
		}
		docs = append(docs, doc)
	}
	return docs, nil
}

// bulkBody renders docs as bulk NDJSON: an index action line per doc, then the
// doc itself.
func bulkBody(docs []map[string]any) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, doc := range docs {
		_ = enc.Encode(map[string]any{"index": map[string]any{"_index": "dev"}})
		_ = enc.Encode(doc)
	}
	return buf.Bytes()
}

// mustRequest builds an *http.Request, panicking on error (test infrastructure:
// a malformed URL is a programming error, not a runtime condition).
func mustRequest(method, url string, body io.Reader) *http.Request {
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		panic(err)
	}
	if body != nil {
		if strings.HasSuffix(url, "/_bulk") {
			req.Header.Set("Content-Type", "application/x-ndjson")
		} else {
			req.Header.Set("Content-Type", "application/json")
		}
	}
	return req
}
