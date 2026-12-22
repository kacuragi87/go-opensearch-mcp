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

// TestIndicesGeneratedWrappers exercises the raw GET wrappers backing the four
// generated core tools (count/explain/msearch). Unlike TestIndicesWrappers
// (SDK typed requests whose body rides on POST), these issue GET with the body
// attached — the generator's endpoint selection always picks GET and the body
// rides on it (spec §Endpoint selection) — so the harness reads the request
// body for every method and asserts it when wantBody is set. Paths are asserted
// against r.URL.EscapedPath so a path-escaped index (my index → my%20index) is
// verified on the wire, and bodies are compared byte-exact: the raw-envelope
// pattern must not round-trip integers above 2^53 through float64.
func TestIndicesGeneratedWrappers(t *testing.T) {
	type call struct {
		name     string
		path     string
		method   string
		run      func(c *Client) ([]byte, error)
		want     string // response body the fake returns and the wrapper must hand back verbatim
		wantBody string // request body to assert; "" skips the assertion
	}
	calls := []call{
		{
			name: "CountRaw no index", path: "/_count", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.CountRaw(context.Background(), "", nil)
			},
			want: `{"count":2}`,
		},
		{
			name: "CountRaw with index", path: "/my-index/_count", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.CountRaw(context.Background(), "my-index", []byte(`{"query":{"term":{"x":{"value":12345678901234567890}}}}`))
			},
			want:     `{"count":2}`,
			wantBody: `{"query":{"term":{"x":{"value":12345678901234567890}}}}`,
		},
		{
			name: "ExplainRaw", path: "/my-index/_explain/1", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.ExplainRaw(context.Background(), "my-index", "1", []byte(`{"query":{"match_all":{}}}`))
			},
			want:     `{"matched":true}`,
			wantBody: `{"query":{"match_all":{}}}`,
		},
		{
			name: "MsearchRaw no index", path: "/_msearch", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.MsearchRaw(context.Background(), "", []byte("{\"index\":{\"_index\":\"i\"}}\n{\"query\":{\"match_all\":{}}}\n"))
			},
			want:     `[{"response":{}},{"response":{}}]`,
			wantBody: "{\"index\":{\"_index\":\"i\"}}\n{\"query\":{\"match_all\":{}}}\n",
		},
		{
			name: "MsearchRaw with index", path: "/my-index/_msearch", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.MsearchRaw(context.Background(), "my-index", []byte("{\"query\":{\"match_all\":{}}}\n"))
			},
			want:     `[{"response":{}}]`,
			wantBody: "{\"query\":{\"match_all\":{}}}\n",
		},
		{
			// Path escaping: url.PathEscape turns the space into %20 on the wire
			// (Python interpolates the raw index; escaping is the house hardening).
			name: "CountRaw escapes index", path: "/my%20index/_count", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.CountRaw(context.Background(), "my index", nil)
			},
			want: `{"count":0}`,
		},
	}
	for _, tc := range calls {
		t.Run(tc.name, func(t *testing.T) {
			var gotPath, gotMethod, gotBody string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.EscapedPath()
				gotMethod = r.Method
				buf := new(bytes.Buffer)
				_, _ = buf.ReadFrom(r.Body)
				gotBody = buf.String()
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
			if tc.wantBody != "" && gotBody != tc.wantBody {
				t.Errorf("request body = %q; want %q", gotBody, tc.wantBody)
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
