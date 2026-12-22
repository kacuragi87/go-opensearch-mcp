package opensearch_client

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestIndicesWrappers exercises the six raw-body wrappers of the indices group
// against an httptest cluster: each asserts the method, path and query the SDK
// request produces, and that the wrapper returns the response body bytes
// verbatim (HijackBody, the ListIndicesRaw pattern).
func TestIndicesWrappers(t *testing.T) {
	type call struct {
		name   string
		path   string
		query  string
		method string
		run    func(c *Client) ([]byte, error)
		want   string
	}
	calls := []call{
		{
			name: "IndexMappingRaw", path: "/my-index/_mapping", method: http.MethodGet,
			run:  func(c *Client) ([]byte, error) { return c.IndexMappingRaw(context.Background(), "my-index") },
			want: `{"my-index":{"mappings":{"properties":{"title":{"type":"text"}}}}}`,
		},
		{
			// The SDK builds /_stats/{metric} into the PATH (IndicesStatsPath
			// joins Index + "_stats" + Metric), matching the Python client's
			// indices.stats(index=..., metric=...) call.
			name: "IndexStatsRaw", path: "/my-index/_stats/search,indexing", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.IndexStatsRaw(context.Background(), "my-index", "search,indexing")
			},
			want: `{"_all":{"primaries":{"docs":{"count":2}}}}`,
		},
		{
			name: "CatShardsRaw", path: "/_cat/shards/my-index", query: "format=json", method: http.MethodGet,
			run:  func(c *Client) ([]byte, error) { return c.CatShardsRaw(context.Background(), "my-index") },
			want: `[{"index":"my-index","shard":"0","prirep":"p","state":"STARTED"}]`,
		},
		{
			name: "CatSegmentsRaw", path: "/_cat/segments/my-index", query: "format=json", method: http.MethodGet,
			run:  func(c *Client) ([]byte, error) { return c.CatSegmentsRaw(context.Background(), "my-index") },
			want: `[{"index":"my-index","shard":"0","segment":"_0"}]`,
		},
		{
			name: "CatSegmentsRaw no index", path: "/_cat/segments", query: "format=json", method: http.MethodGet,
			run:  func(c *Client) ([]byte, error) { return c.CatSegmentsRaw(context.Background(), "") },
			want: `[{"index":"other","shard":"0","segment":"_0"}]`,
		},
		{
			name: "CatAllocationRaw", path: "/_cat/allocation", query: "format=json", method: http.MethodGet,
			run:  func(c *Client) ([]byte, error) { return c.CatAllocationRaw(context.Background()) },
			want: `[{"shards":"0","disk.percent":"3"}]`,
		},
		{
			name: "SearchRaw", path: "/my-index/_search", method: http.MethodPost,
			run: func(c *Client) ([]byte, error) {
				return c.SearchRaw(context.Background(), "my-index", []byte(`{"query":{"match_all":{}}}`))
			},
			want: `{"took":1,"hits":{"hits":[]}}`,
		},
	}
	for _, tc := range calls {
		t.Run(tc.name, func(t *testing.T) {
			var gotPath, gotQuery, gotMethod, gotBody string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				gotQuery = r.URL.RawQuery
				gotMethod = r.Method
				if tc.method == http.MethodPost {
					buf := new(bytes.Buffer)
					_, _ = buf.ReadFrom(r.Body)
					gotBody = buf.String()
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.want))
			}))
			defer srv.Close()

			c, err := New(context.Background(), Config{URL: []string{srv.URL}, SSLVerify: false}, nil)
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			defer c.Close()

			got, err := tc.run(c)
			if err != nil {
				t.Fatalf("wrapper: %v", err)
			}
			if string(got) != tc.want {
				t.Errorf("body = %q; want %q", got, tc.want)
			}
			if gotPath != tc.path {
				t.Errorf("path = %q; want %q", gotPath, tc.path)
			}
			if gotMethod != tc.method {
				t.Errorf("method = %q; want %q", gotMethod, tc.method)
			}
			if tc.query != "" && gotQuery != tc.query {
				t.Errorf("query = %q; want %q", gotQuery, tc.query)
			}
			if tc.method == http.MethodPost && !strings.Contains(gotBody, "match_all") {
				t.Errorf("request body = %q; want it to contain the query", gotBody)
			}
		})
	}
}

// TestSearchRawCancelAfterTimeInterval pins the query_timeout feature: when
// Config.QueryTimeout is set, SearchRaw sends cancel_after_time_interval as a
// query param on the _search request (Python helper.py:138-142 sends the same
// param from OPENSEARCH_QUERY_TIMEOUT). When unset (zero), no param is sent.
func TestSearchRawCancelAfterTimeInterval(t *testing.T) {
	type tc struct {
		name      string
		timeout   time.Duration
		wantParam string // expected cancel_after_time_interval value; "" means absent
	}
	cases := []tc{
		{name: "unset sends no param", timeout: 0, wantParam: ""},
		// time.Duration.String() renders 2500ms as "2.5s"; OpenSearch accepts
		// that time-unit spelling for cancel_after_time_interval.
		{name: "set sends the interval", timeout: 2500 * time.Millisecond, wantParam: "2.5s"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var gotQuery string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotQuery = r.URL.RawQuery
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"took":1,"hits":{"hits":[]}}`))
			}))
			defer srv.Close()

			cl := newTestClient(t, srv.URL, func(cfg *Config) {
				cfg.QueryTimeout = c.timeout
			})
			if _, err := cl.SearchRaw(context.Background(), "my-index", []byte(`{"query":{"match_all":{}}}`)); err != nil {
				t.Fatalf("SearchRaw: %v", err)
			}
			if c.wantParam == "" {
				if strings.Contains(gotQuery, "cancel_after_time_interval") {
					t.Errorf("query = %q; want no cancel_after_time_interval when QueryTimeout is unset", gotQuery)
				}
				return
			}
			if !strings.Contains(gotQuery, "cancel_after_time_interval="+c.wantParam) {
				t.Errorf("query = %q; want it to contain cancel_after_time_interval=%s", gotQuery, c.wantParam)
			}
		})
	}
}
