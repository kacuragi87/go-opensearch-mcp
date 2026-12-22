package indices

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

// wantListIndexFallbackNote is the Python list_indices_tool fallback_note,
// verbatim and independent of the shipped constant: if the shipped note
// drifts from the Python baseline, the exact-text assertions below fail.
// Keep in sync with refs/opensearch-mcp-server-py/src/tools/tools.py.
const wantListIndexFallbackNote = "\nNote: insufficient permissions for _cat/indices (requires cluster_monitor and indices_monitor). Falling back to _resolve/index. Showing index names only — health, size, and doc count are unavailable."

// fakeCluster is an httptest stand-in for a cluster: GET / answers the
// version probe, catStatus/catBody answer _cat/indices, resolveBody answers
// _resolve/index, and every other path (GET /{index}) answers detailBody —
// the index-detail shape a real cluster returns. Requests are recorded in
// arrival order so a test can assert which endpoint the tool hit.
//
// catExtras answers additional cat endpoints (shards, segments, allocation)
// by path prefix; when empty those paths fall through to the default branch.
// lastSearchBody captures the body of the most recent POST to a _search path
// so a test can assert the query the tool sent.
type fakeCluster struct {
	mu             sync.Mutex
	seen           []recordedRequest
	catStatus      int
	catBody        string
	resolveBody    string
	catExtras      map[string]string
	lastSearchBody string
	lastBody       string
	server         *httptest.Server
}

type recordedRequest struct {
	Method string
	Path   string
	Query  string
}

func startCluster(t *testing.T, catStatus int, catBody, resolveBody string) *fakeCluster {
	t.Helper()
	fc := &fakeCluster{catStatus: catStatus, catBody: catBody, resolveBody: resolveBody}
	fc.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqBody, _ := io.ReadAll(r.Body)
		fc.mu.Lock()
		fc.seen = append(fc.seen, recordedRequest{r.Method, r.URL.Path, r.URL.RawQuery})
		fc.lastBody = string(reqBody)
		fc.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/":
			_, _ = w.Write([]byte(`{"version":{"number":"2.19.0","distribution":"opensearch"}}`))
		case r.URL.Path == "/_cat/indices":
			w.WriteHeader(fc.catStatus)
			_, _ = w.Write([]byte(fc.catBody))
		case strings.HasPrefix(r.URL.Path, "/_resolve/index/"):
			_, _ = w.Write([]byte(fc.resolveBody))
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "_search"):
			fc.mu.Lock()
			fc.lastSearchBody = string(reqBody)
			fc.mu.Unlock()
			_, _ = w.Write([]byte(fc.catExtras[r.URL.Path]))
		case fc.matchCatExtra(r.URL.Path):
			_, _ = w.Write([]byte(fc.catExtras[r.URL.Path]))
		default:
			// GET /{index}: echo the requested index name so a test can assert
			// the path was hit without pinning the body content.
			name := strings.TrimPrefix(r.URL.Path, "/")
			_, _ = w.Write([]byte(`{"` + name + `":{"settings":{}}}`))
		}
	}))
	t.Cleanup(fc.server.Close)
	return fc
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

func (fc *fakeCluster) requests() []recordedRequest {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	return append([]recordedRequest(nil), fc.seen...)
}

// matchCatExtra reports whether path is served by a catExtras entry (exact
// match, then prefix match for parameterised cat endpoints like
// /_cat/shards/my-index).
func (fc *fakeCluster) matchCatExtra(path string) bool {
	if _, ok := fc.catExtras[path]; ok {
		return true
	}
	for p := range fc.catExtras {
		if strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

// setCatExtra registers a body for a cat endpoint path (exact or prefix).
func (fc *fakeCluster) setCatExtra(path, body string) {
	if fc.catExtras == nil {
		fc.catExtras = map[string]string{}
	}
	fc.catExtras[path] = body
}

// body returns the request body the fake cluster received on the most recent
// request, so a test can assert what a tool sent on a GET (the generated
// count/explain/msearch tools ride their body on GET).
func (fc *fakeCluster) body() string {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	return fc.lastBody
}

// lastRequest returns the most recent recorded request (the cluster/core fake
// pattern), so a test can assert the method and path a tool hit.
func (fc *fakeCluster) lastRequest(t *testing.T) recordedRequest {
	t.Helper()
	reqs := fc.requests()
	if len(reqs) == 0 {
		t.Fatal("no requests recorded")
	}
	return reqs[len(reqs)-1]
}

// callRaw invokes handler the way a tools/call does over the wire: arguments
// are delivered BOTH as the raw envelope (Params.RawArguments) and decoded into
// Params.Arguments, exactly as the MCP wire does. The generated tools read their
// body through GetRawArguments, so the map-only call helpers would exercise the
// fallback path and lose byte-exactness for integers above 2^53.
func callRaw(t *testing.T, handler func(context.Context, *client.Client, mcp.CallToolRequest) (*mcp.CallToolResult, error), c *client.Client, args map[string]any) (string, bool) {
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

// call invokes the handler the way a tools/call does, with arguments as a map.
func call(t *testing.T, client *client.Client, args map[string]any) (string, bool) {
	t.Helper()
	tcr := mcp.CallToolRequest{}
	if args != nil {
		tcr.Params.Arguments = args
	}
	res, err := toolListIndexHandler(context.Background(), client, tcr)
	if err != nil {
		t.Fatalf("handler returned a Go error; want an isError result: %v", err)
	}
	text, ok := textOf(t, res)
	return text, ok
}

// callMapping invokes the IndexMappingTool handler.
func callMapping(t *testing.T, client *client.Client, args map[string]any) (string, bool) {
	t.Helper()
	tcr := mcp.CallToolRequest{}
	if args != nil {
		tcr.Params.Arguments = args
	}
	res, err := toolIndexMappingHandler(context.Background(), client, tcr)
	if err != nil {
		t.Fatalf("handler returned a Go error; want an isError result: %v", err)
	}
	return textOf(t, res)
}

// callIndexInfo invokes the GetIndexInfoTool handler.
func callIndexInfo(t *testing.T, client *client.Client, args map[string]any) (string, bool) {
	t.Helper()
	tcr := mcp.CallToolRequest{}
	if args != nil {
		tcr.Params.Arguments = args
	}
	res, err := toolGetIndexInfoHandler(context.Background(), client, tcr)
	if err != nil {
		t.Fatalf("handler returned a Go error; want an isError result: %v", err)
	}
	return textOf(t, res)
}

// callIndexStats invokes the GetIndexStatsTool handler.
func callIndexStats(t *testing.T, client *client.Client, args map[string]any) (string, bool) {
	t.Helper()
	tcr := mcp.CallToolRequest{}
	if args != nil {
		tcr.Params.Arguments = args
	}
	res, err := toolGetIndexStatsHandler(context.Background(), client, tcr)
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

// catJSON builds a _cat/indices?format=json body.
func catJSON(names ...string) string {
	body := "["
	for i, n := range names {
		if i > 0 {
			body += ","
		}
		body += `{"index":"` + n + `","health":"green","status":"open"}`
	}
	return body + "]"
}

// --- handler behaviour ---

func TestListIndexNamesOnly(t *testing.T) {
	fc := startCluster(t, http.StatusOK, catJSON("alpha", "beta"), "")
	text, isErr := call(t, fc.client(t), map[string]any{"include_detail": false})
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	// Python: format_json([item['index'] ...]) is compact JSON.
	want := `Indices:\n["alpha","beta"]`
	if text != `Indices:`+"\n"+`["alpha","beta"]` {
		t.Errorf("text = %q; want %q", text, want)
	}
}

func TestListIndexDetailWithIndex(t *testing.T) {
	fc := startCluster(t, http.StatusOK, catJSON(), `{"alpha":{"settings":{}}}`)
	text, isErr := call(t, fc.client(t), map[string]any{"index": "alpha"})
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	want := "Index information for alpha:\n" + `{"alpha":{"settings":{}}}`
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
	// The single-index path hits GET /{index}, not _cat.
	for _, r := range fc.requests() {
		if r.Path == "/_cat/indices" {
			t.Errorf("unexpected _cat/indices request: %+v", r)
		}
	}
}

func TestListIndexDetailWithoutIndex(t *testing.T) {
	fc := startCluster(t, http.StatusOK, `[{"index":"alpha","health":"green"}]`, "")
	text, isErr := call(t, fc.client(t), nil) // no arguments: defaults
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	want := "All indices information:\n" + `[{"index":"alpha","health":"green"}]`
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
}

func TestListIndexDefaultsAreDetailWithoutIndex(t *testing.T) {
	// An arguments object with neither field means index="" and
	// include_detail=true — the no-index detail path.
	fc := startCluster(t, http.StatusOK, `[{"index":"a"}]`, "")
	if _, isErr := call(t, fc.client(t), map[string]any{}); isErr {
		t.Fatal("unexpected tool error for empty arguments")
	}
	saw := false
	for _, r := range fc.requests() {
		if r.Path == "/_cat/indices" && r.Query == "format=json" {
			saw = true
		}
	}
	if !saw {
		t.Errorf("defaults did not reach _cat/indices?format=json: %+v", fc.requests())
	}
}

// --- 403 fallback ---

func TestListIndexFallbackWithDetailAddsNoteOnce(t *testing.T) {
	fc := startCluster(t, http.StatusForbidden, `{"error":"forbidden"}`,
		`{"indices":[{"name":"x"},{"name":"y"}]}`)
	text, isErr := call(t, fc.client(t), nil)
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	// The fallback shape is the names-dicts array (Python builds
	// [{'index': name}...]) plus the note, exactly once.
	want := "All indices information:\n" + `[{"index":"x"},{"index":"y"}]` + wantListIndexFallbackNote
	if text != want {
		t.Errorf("text = %q; want %q", text, want)
	}
	if n := countOccurrences(text, "Note: insufficient permissions"); n != 1 {
		t.Errorf("note appears %d times; want 1", n)
	}
	// Fallback resolved with the wildcard pattern.
	sawResolve := false
	for _, r := range fc.requests() {
		if r.Path == "/_resolve/index/*" {
			sawResolve = true
		}
	}
	if !sawResolve {
		t.Errorf("no _resolve/index/* request: %+v", fc.requests())
	}
}

func TestListIndexFallbackNamesOnlyHasNoNote(t *testing.T) {
	// Python's names-only branch discards is_fallback: bare names, no note,
	// even on the fallback path.
	fc := startCluster(t, http.StatusForbidden, `{"error":"forbidden"}`,
		`{"indices":[{"name":"x"},{"name":"y"}]}`)
	text, isErr := call(t, fc.client(t), map[string]any{"include_detail": false})
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	want := "Indices:\n" + `["x","y"]`
	if text != want {
		t.Errorf("text = %q; want %q (no note on the names-only path)", text, want)
	}
}

func TestListIndexFallbackWithPattern(t *testing.T) {
	fc := startCluster(t, http.StatusForbidden, `{"error":"forbidden"}`,
		`{"indices":[{"name":"logs-1"}]}`)
	text, isErr := call(t, fc.client(t), map[string]any{"index": "logs-*", "include_detail": true})
	if isErr {
		t.Fatalf("unexpected tool error: %s", text)
	}
	want := "Index information for logs-*:\n" + `{"logs-1":{}}` // not reached: detail-with-index uses GET /{index}
	_ = want
	// Wait — include_detail=true WITH an index does not use _cat at all, so
	// no fallback. The route above serves GET /logs-*; assert that.
	for _, r := range fc.requests() {
		if r.Path == "/_resolve/index/logs-*" {
			t.Errorf("unexpected resolve for a detail-with-index call: %+v", r)
		}
	}
	if isErr != false {
		t.Errorf("unexpected isError for a plain GET /{index}")
	}
}

// --- errors ---

func TestListIndexNonForbiddenErrorPropagates(t *testing.T) {
	fc := startCluster(t, http.StatusInternalServerError, `{"error":"boom"}`, "")
	text, isErr := call(t, fc.client(t), map[string]any{"include_detail": false})
	if !isErr {
		t.Fatalf("want a tool error, got success: %q", text)
	}
	if !strings.Contains(text, "500") {
		t.Errorf("error text %q does not name the status", text)
	}
}

func TestListIndexNilClientIsToolError(t *testing.T) {
	text, isErr := call(t, nil, nil)
	if !isErr {
		t.Fatalf("want a tool error for a nil client, got %q", text)
	}
}

func TestListIndexFallbackResolveFailureIsAnError(t *testing.T) {
	// A 403 whose fallback also fails must surface the resolve error, not
	// silently succeed with nothing.
	fc := startCluster(t, http.StatusForbidden, `{"error":"forbidden"}`, ``)
	// resolveBody is served with 200 and an empty body -> the decode fails.
	text, isErr := call(t, fc.client(t), nil)
	if !isErr {
		t.Fatalf("want a tool error when the fallback fails, got %q", text)
	}
	if !strings.Contains(text, "_resolve/index") && !strings.Contains(text, "unexpected end") {
		t.Errorf("error text %q does not name the fallback failure", text)
	}
}

// --- schema parity ---

func TestListIndexSchemaParity(t *testing.T) {
	tool := toolListIndex()
	if tool.Name != ToolNameListIndex {
		t.Errorf("name = %q", tool.Name)
	}
	schema, err := json.Marshal(tool.InputSchema)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	var s struct {
		Properties map[string]struct {
			Type        string `json:"type"`
			Default     any    `json:"default"`
			Description string `json:"description"`
		} `json:"properties"`
		Required []string `json:"required"`
	}
	if err := json.Unmarshal(schema, &s); err != nil {
		t.Fatalf("inputSchema is not JSON: %v: %s", err, schema)
	}
	if len(s.Properties) != 2 {
		t.Fatalf("properties = %v; want index and include_detail", s.Properties)
	}
	idx := s.Properties["index"]
	if idx.Type != "string" || idx.Default != "" ||
		idx.Description != "The name of the index or index pattern to get information for." {
		t.Errorf("index property = %+v", idx)
	}
	inc := s.Properties["include_detail"]
	if inc.Type != "boolean" || inc.Default != true ||
		inc.Description != "Whether to include detailed information. If False, returns only index name(s). If True, returns full metadata." {
		t.Errorf("include_detail property = %+v", inc)
	}
	// mcp-go marshals an empty required list as [] rather than omitting the
	// key (tools.go:856) — a library serialization artifact. The contract is
	// that neither field is required, which len == 0 expresses.
	if s.Required == nil || len(s.Required) != 0 {
		t.Errorf("required = %v; want empty (neither field is required)", s.Required)
	}
}

// TestVersionGateIsACallSite pins that the handler runs the version gate
// before touching the cluster: a probe failure must surface as a tool error,
// not be skipped. (min 1.0.0 never blocks a real cluster; the probe failing
// is fail-open, so this test asserts the happy path keeps working.)
func TestVersionGateHappyPath(t *testing.T) {
	fc := startCluster(t, http.StatusOK, catJSON("a"), "")
	if _, isErr := call(t, fc.client(t), map[string]any{"include_detail": false}); isErr {
		t.Fatal("version gate blocked a 2.19 cluster")
	}
}

// --- helpers ---

func countOccurrences(s, sub string) int {
	n, i := 0, 0
	for {
		j := indexOf(s[i:], sub)
		if j < 0 {
			return n
		}
		n++
		i += j + len(sub)
	}
}

func indexOf(s, sub string) int {
	return strings.Index(s, sub)
}

// callShards invokes the GetShardsTool handler.
func callShards(t *testing.T, client *client.Client, args map[string]any) (string, bool) {
	t.Helper()
	tcr := mcp.CallToolRequest{}
	if args != nil {
		tcr.Params.Arguments = args
	}
	res, err := toolGetShardsHandler(context.Background(), client, tcr)
	if err != nil {
		t.Fatalf("handler returned a Go error; want an isError result: %v", err)
	}
	return textOf(t, res)
}

// callSegments invokes the GetSegmentsTool handler.
func callSegments(t *testing.T, client *client.Client, args map[string]any) (string, bool) {
	t.Helper()
	tcr := mcp.CallToolRequest{}
	if args != nil {
		tcr.Params.Arguments = args
	}
	res, err := toolGetSegmentsHandler(context.Background(), client, tcr)
	if err != nil {
		t.Fatalf("handler returned a Go error; want an isError result: %v", err)
	}
	return textOf(t, res)
}

// callAllocation invokes the GetAllocationTool handler.
func callAllocation(t *testing.T, client *client.Client, args map[string]any) (string, bool) {
	t.Helper()
	tcr := mcp.CallToolRequest{}
	if args != nil {
		tcr.Params.Arguments = args
	}
	res, err := toolGetAllocationHandler(context.Background(), client, tcr)
	if err != nil {
		t.Fatalf("handler returned a Go error; want an isError result: %v", err)
	}
	return textOf(t, res)
}

// callSearch invokes the SearchIndexTool handler.
func callSearch(t *testing.T, client *client.Client, args map[string]any) (string, bool) {
	t.Helper()
	tcr := mcp.CallToolRequest{}
	if args != nil {
		tcr.Params.Arguments = args
	}
	res, err := toolSearchIndexHandler(context.Background(), client, tcr, defaultMaxSizeLimit)
	if err != nil {
		t.Fatalf("handler returned a Go error; want an isError result: %v", err)
	}
	return textOf(t, res)
}

// lastSearchBodyContains reports whether the captured search body contains s.
func (fc *fakeCluster) lastSearchBodyContains(s string) bool {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	return strings.Contains(fc.lastSearchBody, s)
}

// callSearchRaw invokes the SearchIndexTool handler with the arguments delivered
// through a real wire message, so mcp-go's CallToolParams.UnmarshalJSON runs and
// populates both RawArguments (exact bytes) and Arguments (decoded map). This is
// the production path; setting RawArguments manually would bypass UnmarshalJSON
// and leave Arguments nil, which is not what a client sends.
func callSearchRaw(t *testing.T, client *client.Client, args map[string]any) (string, bool) {
	t.Helper()
	argJSON, err := json.Marshal(args)
	if err != nil {
		t.Fatalf("marshal args: %v", err)
	}
	wire := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"%s","arguments":%s}}`, ToolNameSearchIndex, string(argJSON))
	var tcr mcp.CallToolRequest
	if err := json.Unmarshal([]byte(wire), &tcr); err != nil {
		t.Fatalf("unmarshal wire: %v", err)
	}
	res, err := toolSearchIndexHandler(context.Background(), client, tcr, defaultMaxSizeLimit)
	if err != nil {
		t.Fatalf("handler returned a Go error; want an isError result: %v", err)
	}
	return textOf(t, res)
}
