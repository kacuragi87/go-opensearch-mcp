package tools_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/agenticmemory"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/cluster"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/core"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/indices"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/search"
	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// withRegex returns a copy of base with the full-catalog regex applied, so a
// test can vary AllowWrite or the category filters while still seeing all 47.
// enabled_tools_regex ".*" is how Python's test fixture reaches the whole
// catalog (conftest.py:524) — the 11 uncategorized indices/cluster reads belong
// to no built-in category, so a category-based enable can no longer reach them.
func withRegex(base tools.Config) tools.Config {
	base.EnabledToolsRegex = []string{".*"}
	return base
}

// The write-only tool names per domain (Python http_methods classification):
// the write filter drops exactly these under AllowWrite:false.
var (
	searchWrites = []string{
		search.ToolNameCreateQuerySet, search.ToolNameSampleQuerySet, search.ToolNameDeleteQuerySet,
		search.ToolNameCreateExperiment, search.ToolNameDeleteExperiment,
		search.ToolNameCreateJudgmentList, search.ToolNameCreateUBIJudgmentList,
		search.ToolNameCreateLLMJudgmentList, search.ToolNameDeleteJudgmentList,
		search.ToolNameCreateSearchConfiguration, search.ToolNameDeleteSearchConfiguration,
	}
	agenticWrites = []string{
		agenticmemory.ToolNameCreateAgenticMemorySession, agenticmemory.ToolNameAddAgenticMemories,
		agenticmemory.ToolNameUpdateAgenticMemory,
		agenticmemory.ToolNameDeleteAgenticMemoryByID, agenticmemory.ToolNameDeleteAgenticMemoryByQuery,
	}
)

// newTestClient builds a client against a stub cluster. Registry tests never
// invoke a handler — registration only builds tool definitions — so the stub
// only has to exist for client.New to have something to point at.
func newTestClient(t *testing.T) *client.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	c, err := client.New(context.Background(), client.Config{URL: []string{srv.URL}, SSLVerify: false}, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// newVersionedTestClient is newTestClient with a GET / reply carrying the
// given version: the fake's probe answer, kept in step with the version the
// gate tests hand to Register so the scenario stays honest. Registry tests
// never invoke a handler, so only the probe reply differs from the default.
func newVersionedTestClient(t *testing.T, version string) *client.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			_, _ = fmt.Fprintf(w, `{"version":{"number":%q,"distribution":"opensearch"}}`, version)
			return
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(srv.Close)
	c, err := client.New(context.Background(), client.Config{URL: []string{srv.URL}, SSLVerify: false}, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// TestRegistryDefaultFilter pins Review Focus 4: an explicit
// {AllowWrite:true, EnabledCategories:[core_tools]} config — what the default
// deployment resolves to — registers exactly the 9 core_tools (Python's list).
// The length check plus every member being present proves none of the others
// leaked in; the 11 uncategorized indices/cluster reads stay out.
func TestRegistryDefaultFilter(t *testing.T) {
	s := mcpgo.NewMCPServer("test", "dev")
	cats := []string{"core_tools"}
	tools.Register(s, newTestClient(t), tools.Config{AllowWrite: true, EnabledCategories: &cats}, nil, nil)

	listed := s.ListTools()
	if len(listed) != 9 {
		t.Fatalf("registered %d tools; want 9 (core_tools default set)", len(listed))
	}
	for _, name := range tools.BuiltinCategoryTools["core_tools"] {
		if _, ok := listed[name]; !ok {
			t.Errorf("core_tools member %s not registered", name)
		}
	}
	// Review Focus 4: an uncategorized read is registered in the catalog but not
	// in the default set — it is reachable only by explicit enable.
	if _, ok := listed[cluster.ToolNameGetClusterState]; ok {
		t.Error("GetClusterStateTool leaked into the default core_tools set; it is uncategorized")
	}
}

// TestRegistryEnableUncategorizedByName pins Review Focus 4's enable-by-name
// leg through the registry, as a deployment actually runs it: the default
// core_tools category plus an uncategorized read named in enabled_tools. The
// named read appears (it was absent by default — see TestRegistryDefaultFilter).
func TestRegistryEnableUncategorizedByName(t *testing.T) {
	s := mcpgo.NewMCPServer("test", "dev")
	cats := []string{"core_tools"}
	tools.Register(s, newTestClient(t), tools.Config{
		AllowWrite:        true,
		EnabledCategories: &cats,
		EnabledTools:      []string{cluster.ToolNameGetClusterState},
	}, nil, nil)

	listed := s.ListTools()
	if _, ok := listed[cluster.ToolNameGetClusterState]; !ok {
		t.Errorf("GetClusterStateTool not registered despite enabled_tools naming it")
	}
	if len(listed) != 10 {
		t.Errorf("registered %d tools; want 10 (9 core_tools + the enabled uncategorized read)", len(listed))
	}
}

// TestRegistryFullCatalog registers the full catalog: the all-enabled regex
// config yields all 47 tools. The fake cluster answers 3.10.1 and the gate gets
// that version, so the happy path runs through the existing assertions.
func TestRegistryFullCatalog(t *testing.T) {
	s := mcpgo.NewMCPServer("test", "dev")
	tools.Register(s, newVersionedTestClient(t, "3.10.1"), withRegex(tools.Config{AllowWrite: true}), nil, &v3101)

	listed := s.ListTools()
	if len(listed) != 47 {
		t.Fatalf("registered %d tools; want 47 (full catalog)", len(listed))
	}
	for _, names := range tools.BuiltinCategoryTools {
		for _, name := range names {
			if _, ok := listed[name]; !ok {
				t.Errorf("category member %s not registered", name)
			}
		}
	}
}

// TestRegistryCategoryStamping pins Review Focus 2: every registered tool
// carries its category in _meta — one sample tool per category. PPLQueryTool
// is the last-wins case: a member of both observability and analytics, and
// the analytics superset stamps it because it resolves last.
func TestRegistryCategoryStamping(t *testing.T) {
	s := mcpgo.NewMCPServer("test", "dev")
	tools.Register(s, newVersionedTestClient(t, "3.10.1"), withRegex(tools.Config{AllowWrite: true}), nil, &v3101)

	for name, want := range map[string]string{
		indices.ToolNameListIndex:                        "core_tools",
		search.ToolNameGetQuerySet:                       "search_relevance",
		agenticmemory.ToolNameCreateAgenticMemorySession: "agentic_memory",
		core.ToolNamePPLQuery:                            "analytics",
	} {
		st, ok := s.ListTools()[name]
		if !ok {
			t.Errorf("%s not registered", name)
			continue
		}
		if st.Tool.Meta == nil || st.Tool.Meta.AdditionalFields == nil {
			t.Errorf("%s has no _meta; want a category stamp", name)
			continue
		}
		if got := st.Tool.Meta.AdditionalFields["category"]; got != want {
			t.Errorf("%s _meta.category = %v; want %q", name, got, want)
		}
	}
}

// TestRegistryWriteFilter pins the write filter against the real registry:
// AllowWrite:false drops exactly the 16 write-only tools (11 search + 5
// agentic memory). PPLQuery survives via bypass_write; GenericApi is not
// write-only — its gate is runtime, in the handler.
func TestRegistryWriteFilter(t *testing.T) {
	s := mcpgo.NewMCPServer("test", "dev")
	tools.Register(s, newTestClient(t), withRegex(tools.Config{AllowWrite: false}), nil, nil)

	listed := s.ListTools()
	if len(listed) != 31 {
		t.Errorf("registered %d tools; want 31 (47 catalog - 16 write-only)", len(listed))
	}
	for _, names := range [][]string{searchWrites, agenticWrites} {
		for _, name := range names {
			if _, ok := listed[name]; ok {
				t.Errorf("write-only %s registered under AllowWrite:false", name)
			}
		}
	}
	for _, name := range []string{core.ToolNamePPLQuery, core.ToolNameGenericOpenSearchAPI} {
		if _, ok := listed[name]; !ok {
			t.Errorf("%s not registered (PPLQuery bypasses the write filter; GenericApi is a read)", name)
		}
	}
}

// TestRegistryAllowWriteCategoriesExempt pins allow_write_categories against
// the real registry: with search_relevance exempted under AllowWrite:false the
// 11 search write tools come back; the agentic-memory writes stay dropped.
func TestRegistryAllowWriteCategoriesExempt(t *testing.T) {
	s := mcpgo.NewMCPServer("test", "dev")
	cfg := withRegex(tools.Config{
		AllowWrite:           false,
		AllowWriteCategories: []string{"search_relevance"},
	})
	tools.Register(s, newTestClient(t), cfg, nil, nil)

	listed := s.ListTools()
	if len(listed) != 42 {
		t.Errorf("registered %d tools; want 42 (47 catalog - 5 non-exempt agentic writes)", len(listed))
	}
	for _, name := range searchWrites {
		if _, ok := listed[name]; !ok {
			t.Errorf("exempt-category write tool %s not registered", name)
		}
	}
	for _, name := range agenticWrites {
		if _, ok := listed[name]; ok {
			t.Errorf("write-only %s registered despite AllowWrite:false", name)
		}
	}
}

// The cluster versions the gate tests probe against: 2.19.0 is the old
// cluster (every search_relevance and agentic_memory tool drops), 3.10.1 the
// current one (no catalog MinVersion exceeds it).
var (
	v219  = client.Version{Major: 2, Minor: 19, Patch: 0}
	v3101 = client.Version{Major: 3, Minor: 10, Patch: 1}
)

// TestVersionGateOldCluster pins the gate against an old cluster: at 2.19.0
// every tool with a higher MinVersion drops — all 19 search_relevance tools
// (min 3.1.0/3.5.0) and all 7 agentic_memory tools (min 3.3.0) — leaving
// exactly 21: the 9 core_tools, the 11 uncategorized indices/cluster reads
// (highest gate GetQueryInsightsTool at 2.12.0), and PPLQueryTool (min 2.0.0).
// The three zero-MinVersion tools (IndexMappingTool, SearchIndexTool,
// ListClustersTool) never drop.
func TestVersionGateOldCluster(t *testing.T) {
	s := mcpgo.NewMCPServer("test", "dev")
	tools.Register(s, newVersionedTestClient(t, "2.19.0"), withRegex(tools.Config{AllowWrite: true}), nil, &v219)

	listed := s.ListTools()
	if len(listed) != 21 {
		t.Fatalf("registered %d tools; want 21 (9 core_tools + 11 uncategorized + PPLQueryTool at cluster 2.19.0)", len(listed))
	}
	for _, name := range tools.BuiltinCategoryTools["core_tools"] {
		if _, ok := listed[name]; !ok {
			t.Errorf("core_tools member %s not registered (MinVersion at or below 2.19.0)", name)
		}
	}
	for _, names := range [][]string{
		tools.BuiltinCategoryTools["search_relevance"],
		tools.BuiltinCategoryTools["agentic_memory"],
	} {
		for _, name := range names {
			if _, ok := listed[name]; ok {
				t.Errorf("%s registered despite MinVersion above cluster 2.19.0", name)
			}
		}
	}
	for _, name := range []string{
		indices.ToolNameIndexMapping, indices.ToolNameSearchIndex, cluster.ToolNameListClusters,
	} {
		if _, ok := listed[name]; !ok {
			t.Errorf("zero-MinVersion tool %s dropped by the gate", name)
		}
	}
	if _, ok := listed[core.ToolNamePPLQuery]; !ok {
		t.Error("PPLQueryTool (MinVersion 2.0.0) not registered at cluster 2.19.0")
	}
}

// TestVersionGateProbeFailure pins the fail-open path: when the startup probe
// cannot read the version, Register receives nil and the gate is skipped —
// the full catalog still registers and serves. The fake errors on every
// request; the probe assertion below keeps the scenario honest.
func TestVersionGateProbeFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"boom"}`))
	}))
	t.Cleanup(srv.Close)
	c, err := client.New(context.Background(), client.Config{URL: []string{srv.URL}, SSLVerify: false}, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	if _, err := c.ClusterVersion(context.Background()); err == nil {
		t.Fatal("probe unexpectedly succeeded; the fake must fail GET /")
	}

	s := mcpgo.NewMCPServer("test", "dev")
	tools.Register(s, c, withRegex(tools.Config{AllowWrite: true}), nil, nil)

	if listed := s.ListTools(); len(listed) != 47 {
		t.Fatalf("registered %d tools; want 47 (fail-open: nil version skips the gate)", len(listed))
	}
}

// TestVersionGateFullCatalog pins the happy path: every MinVersion in the
// catalog is at most 3.5.0, so a 3.10.1 cluster drops nothing — all 47.
func TestVersionGateFullCatalog(t *testing.T) {
	s := mcpgo.NewMCPServer("test", "dev")
	tools.Register(s, newVersionedTestClient(t, "3.10.1"), withRegex(tools.Config{AllowWrite: true}), nil, &v3101)

	if listed := s.ListTools(); len(listed) != 47 {
		t.Fatalf("registered %d tools; want 47 (cluster 3.10.1, no MinVersion above it)", len(listed))
	}
}

// TestSearchIndexMaxSizeLimitOverride pins the config chain: an override on
// SearchIndexTool.MaxSizeLimit clamps the request size below the default 100.
// The zero-value-ish config exercises the filter's unset paths: nil
// EnabledCategories means no enabled filter, and SearchIndex is a read, so it
// survives even with AllowWrite false.
func TestSearchIndexMaxSizeLimitOverride(t *testing.T) {
	var searchBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/":
			_, _ = w.Write([]byte(`{"version":{"number":"2.19.0","distribution":"opensearch"}}`))
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "_search"):
			buf := new(bytes.Buffer)
			_, _ = buf.ReadFrom(r.Body)
			searchBody = buf.String()
			_, _ = w.Write([]byte(`{"took":1,"hits":{"hits":[]}}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	}))
	defer srv.Close()

	c, err := client.New(context.Background(), client.Config{URL: []string{srv.URL}, SSLVerify: false}, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer c.Close()

	maxSize := 20
	cfg := tools.Config{
		Indices: indices.Config{
			SearchIndex: indices.SearchIndexConfig{MaxSizeLimit: &maxSize},
		},
	}

	s := mcpgo.NewMCPServer("test", "dev")
	tools.Register(s, c, cfg, nil, nil)

	tcr := mcp.CallToolRequest{}
	tcr.Params.Name = indices.ToolNameSearchIndex
	tcr.Params.Arguments = map[string]any{
		"index":     "my-index",
		"query_dsl": `{"match_all":{}}`,
		"size":      500,
	}
	tool := s.ListTools()[indices.ToolNameSearchIndex]
	if tool == nil {
		t.Fatal("SearchIndexTool not registered")
	}
	res, err := tool.Handler(context.Background(), tcr)
	if err != nil {
		t.Fatalf("handler returned a Go error: %v", err)
	}
	if res.IsError {
		t.Fatalf("tool error: %v", res.Content)
	}
	// The override (20) beats the default (100).
	if !strings.Contains(searchBody, `"size":20`) {
		t.Errorf("search body = %q; want size clamped to the override 20", searchBody)
	}
	// Sanity: the body is valid JSON with the query.
	var m map[string]any
	if err := json.Unmarshal([]byte(searchBody), &m); err != nil {
		t.Fatalf("search body is not valid JSON: %v", err)
	}
}
