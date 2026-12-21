package opensearch_client

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestAgenticMemoryWrappers exercises the agentic memory group wrappers
// against an httptest cluster: one entry per wrapper asserting the method,
// path, request body (for the wrappers that carry one) and verbatim
// response. The search_group_test pattern; the fake server answers each
// registered method+path.
func TestAgenticMemoryWrappers(t *testing.T) {
	type call struct {
		name   string
		method string
		path   string // expected request path (escaped form, r.URL.EscapedPath)
		body   string // expected request body; "" means no body may be sent
		run    func(c *Client) ([]byte, error)
		want   string // expected response body
	}
	calls := []call{
		{
			name: "CreateAgenticMemorySessionRaw", method: http.MethodPost,
			path: "/_plugins/_ml/memory_containers/c-1/memories/sessions",
			body: `{"input_text":"remember the milk"}`,
			run: func(c *Client) ([]byte, error) {
				return c.CreateAgenticMemorySessionRaw(context.Background(), "c-1", []byte(`{"input_text":"remember the milk"}`))
			},
			want: `{"session_id":"s-1","container_id":"c-1"}`,
		},
		{
			name: "AddAgenticMemoriesRaw", method: http.MethodPost,
			path: "/_plugins/_ml/memory_containers/c-1/memories",
			body: `{"messages":[{"role":"user","content":"hi"}]}`,
			run: func(c *Client) ([]byte, error) {
				return c.AddAgenticMemoriesRaw(context.Background(), "c-1", []byte(`{"messages":[{"role":"user","content":"hi"}]}`))
			},
			want: `{"memory_ids":["m-1"]}`,
		},
		{
			name: "GetAgenticMemoryRaw", method: http.MethodGet,
			path: "/_plugins/_ml/memory_containers/c-1/memories/conversation/m-1",
			run: func(c *Client) ([]byte, error) {
				return c.GetAgenticMemoryRaw(context.Background(), "c-1", "conversation", "m-1")
			},
			want: `{"id":"m-1","memory_type":"conversation"}`,
		},
		{
			name: "UpdateAgenticMemoryRaw", method: http.MethodPut,
			path: "/_plugins/_ml/memory_containers/c-1/memories/conversation/m-1",
			body: `{"text":"updated"}`,
			run: func(c *Client) ([]byte, error) {
				return c.UpdateAgenticMemoryRaw(context.Background(), "c-1", "conversation", "m-1", []byte(`{"text":"updated"}`))
			},
			want: `{"result":"updated"}`,
		},
		{
			name: "DeleteAgenticMemoryByIDRaw", method: http.MethodDelete,
			path: "/_plugins/_ml/memory_containers/c-1/memories/conversation/m-1",
			run: func(c *Client) ([]byte, error) {
				return c.DeleteAgenticMemoryByIDRaw(context.Background(), "c-1", "conversation", "m-1")
			},
			want: `{"result":"deleted"}`,
		},
		{
			name: "DeleteAgenticMemoryByQueryRaw", method: http.MethodPost,
			path: "/_plugins/_ml/memory_containers/c-1/memories/conversation/_delete_by_query",
			body: `{"query":{"match_all":{}}}`,
			run: func(c *Client) ([]byte, error) {
				return c.DeleteAgenticMemoryByQueryRaw(context.Background(), "c-1", "conversation", []byte(`{"query":{"match_all":{}}}`))
			},
			want: `{"deleted":1}`,
		},
		{
			// The search body rides the GET, like the reference's
			// transport.perform_request.
			name: "SearchAgenticMemoryRaw", method: http.MethodGet,
			path: "/_plugins/_ml/memory_containers/c-1/memories/conversation/_search",
			body: `{"query":{"match_all":{}},"size":5}`,
			run: func(c *Client) ([]byte, error) {
				return c.SearchAgenticMemoryRaw(context.Background(), "c-1", "conversation", []byte(`{"query":{"match_all":{}},"size":5}`))
			},
			want: `{"hits":{"hits":[]}}`,
		},
		{
			// Review Focus 5: every segment is escaped, so a container ID
			// with a space must arrive percent-encoded on the wire.
			name: "AddAgenticMemoriesRaw escapes space in container ID", method: http.MethodPost,
			path: "/_plugins/_ml/memory_containers/my%20container/memories",
			body: `{"messages":[{"role":"user","content":"hi"}]}`,
			run: func(c *Client) ([]byte, error) {
				return c.AddAgenticMemoriesRaw(context.Background(), "my container", []byte(`{"messages":[{"role":"user","content":"hi"}]}`))
			},
			want: `{"memory_ids":["m-1"]}`,
		},
		{
			// memoryType/id segments escape the same way: a slash in the
			// id must not become a path separator on the wire.
			name: "GetAgenticMemoryRaw escapes slash in memory id", method: http.MethodGet,
			path: "/_plugins/_ml/memory_containers/c-1/memories/conversation/a%2Fb",
			run: func(c *Client) ([]byte, error) {
				return c.GetAgenticMemoryRaw(context.Background(), "c-1", "conversation", "a/b")
			},
			want: `{"id":"a/b","memory_type":"conversation"}`,
		},
	}

	// Keyed by method+path: Get/Update/DeleteByID share one path, so the
	// method disambiguates the response.
	responses := make(map[string]string, len(calls))
	for _, tc := range calls {
		responses[tc.method+" "+tc.path] = tc.want
	}

	for _, tc := range calls {
		t.Run(tc.name, func(t *testing.T) {
			var gotPath, gotMethod, gotBody string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.EscapedPath()
				gotMethod = r.Method
				if r.Body != nil {
					buf := new(bytes.Buffer)
					_, _ = buf.ReadFrom(r.Body)
					gotBody = buf.String()
				}
				resp, ok := responses[r.Method+" "+r.URL.EscapedPath()]
				if !ok {
					t.Errorf("unexpected %s %q", r.Method, r.URL.EscapedPath())
					w.WriteHeader(http.StatusNotFound)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(resp))
			}))
			defer srv.Close()

			c, err := New(context.Background(), Config{URL: []string{srv.URL}, SSLVerify: false}, nil)
			if err != nil {
				t.Fatalf("New: %v", err)
			}
			defer func() { _ = c.Close() }()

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
			if tc.body != "" && gotBody != tc.body {
				t.Errorf("request body = %q; want %q", gotBody, tc.body)
			}
			if tc.body == "" && gotBody != "" {
				t.Errorf("request body = %q; want none", gotBody)
			}
		})
	}
}
