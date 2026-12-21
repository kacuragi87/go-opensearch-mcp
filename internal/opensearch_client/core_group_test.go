package opensearch_client

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// TestCoreWrappers exercises the core group wrappers against an httptest
// server: each asserts the method, path, query, body and headers the request
// carries, and that the wrapper returns the response body bytes verbatim
// (the cluster_group_test pattern).
func TestCoreWrappers(t *testing.T) {
	type call struct {
		name    string
		path    string
		query   string
		method  string
		body    string
		headers map[string]string
		run     func(c *Client) ([]byte, error)
		want    string
	}
	calls := []call{
		{
			// jdbc is the PPL default and must not be sent as a param
			// (Python helper.py sends params only when fmt != "jdbc").
			name: "PPLQueryRaw jdbc default", path: "/_plugins/_ppl", method: http.MethodPost,
			body: `{"query":"source=dev | head 1"}`,
			run: func(c *Client) ([]byte, error) {
				return c.PPLQueryRaw(context.Background(), "source=dev | head 1", "jdbc")
			},
			want: `{"schema":[],"datarows":[["a"]]}`,
		},
		{
			name: "PPLQueryRaw csv format", path: "/_plugins/_ppl", query: "format=csv", method: http.MethodPost,
			body: `{"query":"source=dev | head 1"}`,
			run: func(c *Client) ([]byte, error) {
				return c.PPLQueryRaw(context.Background(), "source=dev | head 1", "csv")
			},
			want: `{"schema":[],"datarows":[["a"]]}`,
		},
		{
			name: "PPLQueryRaw raw format", path: "/_plugins/_ppl", query: "format=raw", method: http.MethodPost,
			body: `{"query":"source=dev | head 1"}`,
			run: func(c *Client) ([]byte, error) {
				return c.PPLQueryRaw(context.Background(), "source=dev | head 1", "raw")
			},
			want: `{"schema":[],"datarows":[["a"]]}`,
		},
		{
			name: "GenericAPIRaw GET no body", path: "/_cat/indices", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.GenericAPIRaw(context.Background(), http.MethodGet, "/_cat/indices", nil, nil, nil)
			},
			want: `[{"index":"dev"}]`,
		},
		{
			name: "GenericAPIRaw POST with query and headers", path: "/dev/_doc", query: "q=a", method: http.MethodPost,
			body:    `{"title":"x"}`,
			headers: map[string]string{"X-Test": "1"},
			run: func(c *Client) ([]byte, error) {
				return c.GenericAPIRaw(context.Background(), http.MethodPost, "/dev/_doc",
					url.Values{"q": {"a"}}, []byte(`{"title":"x"}`), map[string]string{"X-Test": "1"})
			},
			want: `{"_index":"dev"}`,
		},
		{
			// A body given with GET must not be sent — the tool decides
			// GET-vs-body; the wrapper must not smuggle it either way.
			name: "GenericAPIRaw GET body not sent", path: "/dev/_search", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.GenericAPIRaw(context.Background(), http.MethodGet, "/dev/_search",
					nil, []byte(`{"query":{"match_all":{}}}`), nil)
			},
			want: `{"hits":{"hits":[]}}`,
		},
	}
	for _, tc := range calls {
		t.Run(tc.name, func(t *testing.T) {
			var gotPath, gotQuery, gotMethod, gotHeader, gotBody string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				gotQuery = r.URL.RawQuery
				gotMethod = r.Method
				gotHeader = r.Header.Get("X-Test")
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
			if tc.query != "" && gotQuery != tc.query {
				t.Errorf("query = %q; want %q", gotQuery, tc.query)
			}
			if tc.query == "" && gotQuery != "" {
				t.Errorf("query = %q; want none", gotQuery)
			}
			if tc.body != "" && gotBody != tc.body {
				t.Errorf("request body = %q; want %q", gotBody, tc.body)
			}
			if tc.body == "" && gotBody != "" {
				t.Errorf("request body = %q; want none", gotBody)
			}
			if tc.headers != nil && gotHeader != tc.headers["X-Test"] {
				t.Errorf("X-Test header = %q; want %q", gotHeader, tc.headers["X-Test"])
			}
		})
	}
}

// TestCoreWrappersErrorMapping pins that an error status maps through the
// typed-error contract: Type ErrNotFound, Status 404 (errors.As).
func TestCoreWrappersErrorMapping(t *testing.T) {
	errBody := `{"error":"index_not_found_exception","status":404}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(errBody))
	}))
	defer srv.Close()

	c, err := New(context.Background(), Config{URL: []string{srv.URL}, SSLVerify: false}, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer c.Close()

	for name, run := range map[string]func() error{
		"PPLQueryRaw": func() error { _, err := c.PPLQueryRaw(context.Background(), "source=dev | head 1", "jdbc"); return err },
		"GenericAPIRaw": func() error {
			_, err := c.GenericAPIRaw(context.Background(), http.MethodGet, "/x", nil, nil, nil)
			return err
		},
	} {
		err := run()
		if err == nil {
			t.Fatalf("%s: expected an error, got nil", name)
		}
		var typed *Error
		if !errors.As(err, &typed) {
			t.Fatalf("%s: error %v is not *Error", name, err)
		}
		if typed.Type != ErrNotFound {
			t.Errorf("%s: type = %q; want %q", name, typed.Type, ErrNotFound)
		}
		if typed.Status != 404 {
			t.Errorf("%s: status = %d; want 404", name, typed.Status)
		}
	}
}
