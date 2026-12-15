package opensearch_client

import (
	"context"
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
		body   string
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

			c, err := New(Config{URL: []string{srv.URL}, SSLVerify: false}, nil)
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

	c, err := New(Config{URL: []string{srv.URL}, SSLVerify: false}, nil)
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
