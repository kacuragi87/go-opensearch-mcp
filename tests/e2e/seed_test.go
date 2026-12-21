package e2e

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestSeedDevIndex exercises seedDevIndex against a fake HTTP server that
// records the requests it receives. The assertions pin the seeding contract:
// DELETE /dev first (idempotent re-runs), PUT /dev with the registry mapping,
// POST /_bulk with the CSV rows, POST /dev/_refresh last.
func TestSeedDevIndex(t *testing.T) {
	var (
		requests []string
		bulkDocs int
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		switch {
		case r.Method == http.MethodDelete && r.URL.Path == "/dev":
			w.WriteHeader(http.StatusNotFound) // idempotent: index does not exist yet
		case r.Method == http.MethodPut && r.URL.Path == "/dev":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"acknowledged":true}`))
		case r.Method == http.MethodPost && r.URL.Path == "/_bulk":
			buf := new(bytes.Buffer)
			_, _ = buf.ReadFrom(r.Body)
			// Count the index action lines (each doc has one).
			bulkDocs += strings.Count(buf.String(), `{"index":{"_index":"dev"`)
			w.Header().Set("Content-Type", "application/x-ndjson")
			_, _ = w.Write([]byte(`{"errors":false,"items":[]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/dev/_refresh":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"_shards":{"total":1,"successful":1,"failed":0}}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer srv.Close()

	n := seedDevIndex(t, srv.URL, "../../tests/testdata/registry-servers.csv")
	if n == 0 {
		t.Fatal("seedDevIndex returned 0 docs")
	}
	if n != bulkDocs {
		t.Errorf("returned count %d != bulk docs %d", n, bulkDocs)
	}

	// The request order must be: DELETE, PUT, bulk(s), refresh.
	if len(requests) < 4 {
		t.Fatalf("requests = %v; want at least 4", requests)
	}
	if requests[0] != "DELETE /dev" {
		t.Errorf("first request = %q; want DELETE /dev", requests[0])
	}
	if requests[1] != "PUT /dev" {
		t.Errorf("second request = %q; want PUT /dev", requests[1])
	}
	if !strings.HasPrefix(requests[2], "POST /_bulk") {
		t.Errorf("third request = %q; want POST /_bulk", requests[2])
	}
	if requests[len(requests)-1] != "POST /dev/_refresh" {
		t.Errorf("last request = %q; want POST /dev/_refresh", requests[len(requests)-1])
	}
	// All bulk requests must be /_bulk.
	for _, req := range requests[2 : len(requests)-1] {
		if !strings.HasPrefix(req, "POST /_bulk") {
			t.Errorf("unexpected middle request: %q", req)
		}
	}
}
