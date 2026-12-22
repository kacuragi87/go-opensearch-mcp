package search

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

// opensearchConfigFor builds a client config pointing at url with verification
// off (httptest certificates are self-signed).
func opensearchConfigFor(url string) client.Config {
	return client.Config{
		URL:       []string{url},
		SSLVerify: false,
		Timeout:   5 * time.Second,
	}
}

// fakeCluster is an httptest stand-in for a cluster, adapted from the indices
// package's fakeCluster: GET / answers the version probe and cluster name,
// every other path answers the body registered for it in bodies (text bodies
// allowed). Requests are recorded in seen for assertions on method/path/query/body.
type fakeCluster struct {
	bodies  map[string]string
	version string
	server  *httptest.Server
	seen    []recordedRequest
}

type recordedRequest struct {
	Method string
	Path   string
	Query  string
	Body   string
}

// startCluster builds a fake cluster answering GET / with the given version
// ("" means the default 2.19.0) and every other path with bodies[path].
func startCluster(t *testing.T, version string, bodies map[string]string) *fakeCluster {
	t.Helper()
	if version == "" {
		version = "2.19.0"
	}
	fc := &fakeCluster{bodies: bodies, version: version}
	fc.server = httptest.NewServer(http.HandlerFunc(fc.handle))
	t.Cleanup(fc.server.Close)
	return fc
}

func (fc *fakeCluster) handle(w http.ResponseWriter, r *http.Request) {
	// Record the request for assertions.
	var bodyStr string
	if r.Body != nil {
		buf := new(bytes.Buffer)
		_, _ = buf.ReadFrom(r.Body)
		bodyStr = buf.String()
		r.Body = io.NopCloser(bytes.NewReader([]byte(bodyStr)))
	}
	fc.seen = append(fc.seen, recordedRequest{r.Method, r.URL.Path, r.URL.RawQuery, bodyStr})

	body, ok := fc.bodies[r.URL.Path]
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/" {
		_, _ = w.Write([]byte(`{"name":"node-1","cluster_name":"docker-cluster","version":{"number":"` + fc.version + `","distribution":"opensearch"}}`))
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	_, _ = w.Write([]byte(body))
}

// lastRequest returns the most recently recorded request.
func (fc *fakeCluster) lastRequest(t *testing.T) recordedRequest {
	t.Helper()
	if len(fc.seen) == 0 {
		t.Fatal("no requests recorded")
	}
	return fc.seen[len(fc.seen)-1]
}

func (fc *fakeCluster) client(t *testing.T) *client.Client {
	t.Helper()
	c, err := client.New(context.Background(), opensearchConfigFor(fc.server.URL), nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// call invokes a handler the way a tools/call does and returns its text and
// isError, failing on a Go error.
func call(t *testing.T, handler func(context.Context, *client.Client, mcp.CallToolRequest) (*mcp.CallToolResult, error), c *client.Client, args map[string]any) (string, bool) {
	t.Helper()
	tcr := mcp.CallToolRequest{}
	if args != nil {
		tcr.Params.Arguments = args
	}
	res, err := handler(context.Background(), c, tcr)
	if err != nil {
		t.Fatalf("handler returned a Go error; want an isError result: %v", err)
	}
	return textOf(t, res)
}

func textOf(t *testing.T, res *mcp.CallToolResult) (string, bool) {
	t.Helper()
	if len(res.Content) == 0 {
		t.Fatal("result has no content")
	}
	tc, ok := res.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("content[0] is %T; want TextContent", res.Content[0])
	}
	return tc.Text, res.IsError
}
