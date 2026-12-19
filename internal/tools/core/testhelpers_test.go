package core

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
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
// allowed). Requests are recorded in arrival order so a test can assert which
// endpoint the tool hit.
type fakeCluster struct {
	mu      sync.Mutex
	seen    []recordedRequest
	bodies  map[string]string
	version string
	server  *httptest.Server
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
	fc.mu.Lock()
	body, _ := io.ReadAll(r.Body)
	fc.seen = append(fc.seen, recordedRequest{r.Method, r.URL.Path, r.URL.RawQuery, string(body)})
	respBody, ok := fc.bodies[r.URL.Path]
	fc.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/" {
		_, _ = w.Write([]byte(`{"name":"node-1","cluster_name":"docker-cluster","version":{"number":"` + fc.version + `","distribution":"opensearch"}}`))
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	_, _ = w.Write([]byte(respBody))
}

func (fc *fakeCluster) client(t *testing.T) *client.Client {
	t.Helper()
	c, err := client.New(opensearchConfigFor(fc.server.URL), nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func (fc *fakeCluster) requests() []recordedRequest {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	return append([]recordedRequest(nil), fc.seen...)
}

// lastRequest returns the most recent recorded request.
func (fc *fakeCluster) lastRequest(t *testing.T) recordedRequest {
	t.Helper()
	reqs := fc.requests()
	if len(reqs) == 0 {
		t.Fatal("no requests recorded")
	}
	return reqs[len(reqs)-1]
}

// call invokes a handler the way a tools/call does and returns its text and
// isError, failing on a Go error. The arguments are delivered the way the MCP
// wire does: the raw envelope is preserved AND Arguments is unmarshalled from
// it, so numbers arrive as float64 exactly as production delivers them — the
// handler then exercises the same decode path the wire drives.
func call(t *testing.T, handler func(context.Context, *client.Client, mcp.CallToolRequest) (*mcp.CallToolResult, error), c *client.Client, args map[string]any) (string, bool) {
	t.Helper()
	tcr := mcp.CallToolRequest{}
	if args != nil {
		raw, err := json.Marshal(args)
		if err != nil {
			t.Fatalf("marshal args: %v", err)
		}
		tcr.Params.RawArguments = raw
		if err := json.Unmarshal(raw, &tcr.Params.Arguments); err != nil {
			t.Fatalf("unmarshal args: %v", err)
		}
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

// clientNewVersionBroken builds a client whose GET / answers 500, so the
// version probe fails and CheckVersion fails open (the request still runs).
func clientNewVersionBroken(t *testing.T) (*client.Client, error) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"probe failed"}`))
	}))
	t.Cleanup(srv.Close)
	c, err := client.New(opensearchConfigFor(srv.URL), nil)
	if err != nil {
		return nil, err
	}
	return c, nil
}
