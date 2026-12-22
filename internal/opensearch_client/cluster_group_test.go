package opensearch_client

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestClusterWrappers exercises the cluster/nodes group wrappers against an
// httptest cluster: each asserts the method, path and query the SDK request
// produces, and that the wrapper returns the response body bytes verbatim
// (the indices_group_test pattern). ClusterName returns a decoded field
// instead of raw bytes, so it is asserted separately.
func TestClusterWrappers(t *testing.T) {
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
			name: "ClusterStateRaw metric+index", path: "/_cluster/state/nodes/dev", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.ClusterStateRaw(context.Background(), "nodes", "dev")
			},
			want: `{"cluster_name":"docker-cluster","version":1}`,
		},
		{
			name: "ClusterStateRaw bare", path: "/_cluster/state", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.ClusterStateRaw(context.Background(), "", "")
			},
			want: `{"cluster_name":"docker-cluster"}`,
		},
		{
			// The SDK renders query params through url.Values.Encode, which
			// percent-escapes the comma; the server decodes it back to "name,ip".
			name: "CatNodesRaw with metrics", path: "/_cat/nodes", query: "format=json&h=name%2Cip", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.CatNodesRaw(context.Background(), "name,ip")
			},
			want: `[{"name":"node-1","ip":"172.17.0.2"}]`,
		},
		{
			name: "CatNodesRaw no metrics", path: "/_cat/nodes", query: "format=json", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.CatNodesRaw(context.Background(), "")
			},
			want: `[{"name":"node-1"}]`,
		},
		{
			name: "NodesInfoRaw node+metric", path: "/_nodes/n1,n2/jvm", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.NodesInfoRaw(context.Background(), "n1,n2", "jvm")
			},
			want: `{"nodes":{"n1":{"jvm":{}}}}`,
		},
		{
			name: "NodesInfoRaw metric only", path: "/_nodes/jvm", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.NodesInfoRaw(context.Background(), "", "jvm")
			},
			want: `{"nodes":{"n1":{"jvm":{}}}}`,
		},
		{
			name: "CatTasksRaw", path: "/_cat/tasks", query: "format=json&s=running_time%3Adesc", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.CatTasksRaw(context.Background())
			},
			want: `[{"id":"n1:1","action":"search"}]`,
		},
		{
			// ClusterHealthRaw is a generated-core-tool wrapper: GET, no body, no
			// query. It rides the coreReq/coreRaw path, not an SDK typed method.
			name: "ClusterHealthRaw no index", path: "/_cluster/health", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.ClusterHealthRaw(context.Background(), "")
			},
			want: `{"status":"green"}`,
		},
		{
			name: "ClusterHealthRaw with index", path: "/_cluster/health/my-index", method: http.MethodGet,
			run: func(c *Client) ([]byte, error) {
				return c.ClusterHealthRaw(context.Background(), "my-index")
			},
			want: `{"status":"green"}`,
		},
	}
	for _, tc := range calls {
		t.Run(tc.name, func(t *testing.T) {
			var gotPath, gotQuery, gotMethod string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				gotQuery = r.URL.RawQuery
				gotMethod = r.Method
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
		})
	}
}

// TestClusterName pins ListClustersTool's option-(a) source: the connected
// cluster's name decoded from GET /.
func TestClusterName(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			t.Errorf("path = %q; want /", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"node-1","cluster_name":"docker-cluster","version":{"number":"2.19.0","distribution":"opensearch"}}`))
	}))
	defer srv.Close()

	c, err := New(context.Background(), Config{URL: []string{srv.URL}, SSLVerify: false}, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer c.Close()

	name, err := c.ClusterName(context.Background())
	if err != nil {
		t.Fatalf("ClusterName: %v", err)
	}
	if name != "docker-cluster" {
		t.Errorf("name = %q; want docker-cluster", name)
	}
}

// TestHotThreadsRaw pins the text endpoint: the response body goes through
// verbatim, and an error status maps through the typed-error contract like
// do[T] does.
func TestHotThreadsRaw(t *testing.T) {
	body := "Hot threads API header [type = cpu]\n  \"quoted\" line"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_nodes/hot_threads" {
			t.Errorf("path = %q; want /_nodes/hot_threads", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	c, err := New(context.Background(), Config{URL: []string{srv.URL}, SSLVerify: false}, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer c.Close()

	got, err := c.HotThreadsRaw(context.Background())
	if err != nil {
		t.Fatalf("HotThreadsRaw: %v", err)
	}
	if string(got) != body {
		t.Errorf("body = %q; want %q", got, body)
	}
}

// TestQueryInsightsRaw pins the endpoint with no SDK typed method.
func TestQueryInsightsRaw(t *testing.T) {
	body := `{"top_queries":[]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/_insights/top_queries" {
			t.Errorf("path = %q; want /_insights/top_queries", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	c, err := New(context.Background(), Config{URL: []string{srv.URL}, SSLVerify: false}, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer c.Close()

	got, err := c.QueryInsightsRaw(context.Background())
	if err != nil {
		t.Fatalf("QueryInsightsRaw: %v", err)
	}
	if string(got) != body {
		t.Errorf("body = %q; want %q", got, body)
	}
}

// TestRawWrappersErrorMapping pins that an error status maps through the
// typed-error contract: Type ErrNotFound, Status 404 (errors.As).
func TestRawWrappersErrorMapping(t *testing.T) {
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
		"HotThreadsRaw":    func() error { _, err := c.HotThreadsRaw(context.Background()); return err },
		"QueryInsightsRaw": func() error { _, err := c.QueryInsightsRaw(context.Background()); return err },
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

// TestClusterStateRawIndexWithoutMetric pins the argument mapping: index
// without metric is rejected by the SDK path builder before any HTTP request,
// and the wrapper classifies it as ErrValidation — a caller-argument failure,
// not an upstream one (error_type is a closed contract set).
func TestClusterStateRawIndexWithoutMetric(t *testing.T) {
	c, err := New(context.Background(), Config{URL: []string{"http://127.0.0.1:1"}, SSLVerify: false}, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer c.Close()

	_, err = c.ClusterStateRaw(context.Background(), "", "dev")
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	var typed *Error
	if !errors.As(err, &typed) {
		t.Fatalf("error %v is not *Error", err)
	}
	if typed.Type != ErrValidation {
		t.Errorf("type = %q; want %q", typed.Type, ErrValidation)
	}
	if typed.Status != 0 {
		t.Errorf("status = %d; want 0 (no request was made)", typed.Status)
	}
}
