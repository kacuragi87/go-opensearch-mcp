package tools_test

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/kacuragi87/go-opensearch-mcp/internal/tools"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/agenticmemory"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/cluster"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/core"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/indices"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/search"
)

// captureLogs redirects the default slog logger into a buffer for the test's
// lifetime so warn-level filter diagnostics can be asserted.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &buf
}

func specNames(specs []tools.ToolSpec) []string {
	names := make([]string, 0, len(specs))
	for _, spec := range specs {
		names = append(names, spec.Name)
	}
	return names
}

func assertNames(t *testing.T, got []tools.ToolSpec, want ...string) {
	t.Helper()
	if names := specNames(got); !slices.Equal(names, want) {
		t.Errorf("specs = %v; want %v", names, want)
	}
}

// writeSpecs is the shared synthetic registry: a read tool, a write-only tool,
// and a write-only tool that bypasses the write filter.
func writeSpecs() []tools.ToolSpec {
	return []tools.ToolSpec{
		{Name: "ReadTool"},
		{Name: "WriteTool", WriteOnly: true},
		{Name: "BypassTool", WriteOnly: true, BypassWrite: true},
	}
}

func TestWriteFilterRemovesWriteOnlyTools(t *testing.T) {
	t.Run("allow_write false drops write-only tools", func(t *testing.T) {
		got := tools.ApplyFilters(writeSpecs(), tools.Config{AllowWrite: false})
		assertNames(t, got, "ReadTool", "BypassTool")
	})

	t.Run("allow_write true keeps every tool", func(t *testing.T) {
		got := tools.ApplyFilters(writeSpecs(), tools.Config{AllowWrite: true})
		assertNames(t, got, "ReadTool", "WriteTool", "BypassTool")
	})
}

func TestWriteFilterExemptCategories(t *testing.T) {
	// The exempt category is user-defined: cfg.Categories maps it to WriteTool,
	// and allow_write_categories names the category. (AllowWriteCategories is
	// the config field Task 2 lands fully; the filter consumes it here.)
	categories := map[string]tools.Category{
		"exempt": {Tools: []string{"WriteTool"}},
	}

	t.Run("exempt category keeps its write tool", func(t *testing.T) {
		specs := append(writeSpecs(), tools.ToolSpec{Name: "OtherWriteTool", WriteOnly: true})
		got := tools.ApplyFilters(specs, tools.Config{
			AllowWrite:           false,
			AllowWriteCategories: []string{"exempt"},
			Categories:           categories,
		})
		// WriteTool survives via the exempt category; OtherWriteTool still
		// falls to the write filter, so the exemption is specific, not global.
		assertNames(t, got, "ReadTool", "WriteTool", "BypassTool")
	})

	t.Run("exempt category matches tool names case-insensitively", func(t *testing.T) {
		lower := map[string]tools.Category{
			"exempt": {Tools: []string{"writetool"}},
		}
		got := tools.ApplyFilters(writeSpecs(), tools.Config{
			AllowWrite:           false,
			AllowWriteCategories: []string{"exempt"},
			Categories:           lower,
		})
		assertNames(t, got, "ReadTool", "WriteTool", "BypassTool")
	})
}

func TestEnabledFilterUnion(t *testing.T) {
	specs := []tools.ToolSpec{
		{Name: "KeepByList"},
		{Name: "KeepByCategory"},
		{Name: "KeepByRegex"},
		{Name: "DropMe"},
	}
	mycat := []string{"mycat"}
	categories := map[string]tools.Category{"mycat": {Tools: []string{"KeepByCategory"}}}

	t.Run("enabled_tools alone", func(t *testing.T) {
		got := tools.ApplyFilters(specs, tools.Config{EnabledTools: []string{"KeepByList"}})
		assertNames(t, got, "KeepByList")
	})

	t.Run("enabled_categories alone", func(t *testing.T) {
		got := tools.ApplyFilters(specs, tools.Config{EnabledCategories: &mycat, Categories: categories})
		assertNames(t, got, "KeepByCategory")
	})

	t.Run("enabled_tools_regex alone", func(t *testing.T) {
		got := tools.ApplyFilters(specs, tools.Config{EnabledToolsRegex: []string{"^KeepByRegex"}})
		assertNames(t, got, "KeepByRegex")
	})

	t.Run("union of all three sources", func(t *testing.T) {
		got := tools.ApplyFilters(specs, tools.Config{
			EnabledTools:      []string{"KeepByList"},
			EnabledCategories: &mycat,
			Categories:        categories,
			EnabledToolsRegex: []string{"^KeepByRegex"},
		})
		assertNames(t, got, "KeepByList", "KeepByCategory", "KeepByRegex")
	})

	t.Run("regex is anchored and case-insensitive like re.match", func(t *testing.T) {
		// Python uses re.match(..., re.IGNORECASE): anchored at the start of
		// the name, case-insensitive. "bylist" only occurs mid-name, so a
		// search-semantics engine would match it and re.match must not.
		got := tools.ApplyFilters(specs, tools.Config{EnabledToolsRegex: []string{"bylist"}})
		if len(got) != 0 {
			t.Errorf("mid-name regex matched %v; want nothing", specNames(got))
		}
		got = tools.ApplyFilters(specs, tools.Config{EnabledToolsRegex: []string{"^keepbylist"}})
		assertNames(t, got, "KeepByList")
	})

	t.Run("explicit empty categories enables the filter with no members", func(t *testing.T) {
		// The EnabledCategories pointer is non-nil but empty: "no categories
		// at all", so only enabled_tools members survive.
		empty := []string{}
		got := tools.ApplyFilters(specs, tools.Config{EnabledCategories: &empty})
		if len(got) != 0 {
			t.Errorf("empty categories kept %v; want nothing", specNames(got))
		}
		got = tools.ApplyFilters(specs, tools.Config{EnabledCategories: &empty, EnabledTools: []string{"KeepByList"}})
		assertNames(t, got, "KeepByList")
	})
}

func TestDisabledWinsOverEnabled(t *testing.T) {
	specs := []tools.ToolSpec{
		{Name: "Both"},
		{Name: "OnlyEnabled"},
		{Name: "Untouched"},
	}

	t.Run("disabled_tools beats enabled_tools", func(t *testing.T) {
		got := tools.ApplyFilters(specs, tools.Config{
			EnabledTools:  []string{"Both", "OnlyEnabled"},
			DisabledTools: []string{"Both"},
		})
		assertNames(t, got, "OnlyEnabled")
	})

	t.Run("disabled categories and regex remove their tools", func(t *testing.T) {
		got := tools.ApplyFilters(specs, tools.Config{
			DisabledCategories: []string{"cat"},
			Categories:         map[string]tools.Category{"cat": {Tools: []string{"Both"}}},
			DisabledToolsRegex: []string{"^Only"},
		})
		assertNames(t, got, "Untouched")
	})
}

func TestUnknownNamesIgnored(t *testing.T) {
	logs := captureLogs(t)
	specs := []tools.ToolSpec{{Name: "RealTool"}, {Name: "OtherTool"}}

	t.Run("unknown enabled tool warns and is ignored", func(t *testing.T) {
		logs.Reset()
		got := tools.ApplyFilters(specs, tools.Config{
			EnabledTools: []string{"NonexistentTool", "RealTool"},
		})
		assertNames(t, got, "RealTool")
		out := logs.String()
		if !strings.Contains(out, "NonexistentTool") || !strings.Contains(out, "level=WARN") {
			t.Errorf("no warn logged for unknown tool; got %q", out)
		}
	})

	t.Run("unknown category warns and leaves tools alone", func(t *testing.T) {
		logs.Reset()
		got := tools.ApplyFilters(specs, tools.Config{DisabledCategories: []string{"NoSuchCategory"}})
		assertNames(t, got, "RealTool", "OtherTool")
		out := logs.String()
		if !strings.Contains(out, "NoSuchCategory") || !strings.Contains(out, "level=WARN") {
			t.Errorf("no warn logged for unknown category; got %q", out)
		}
	})
}

func TestFilterOrder(t *testing.T) {
	specs := []tools.ToolSpec{{Name: "WriteTool", WriteOnly: true}}
	// WriteTool survives the write filter via the exempt category ...
	base := tools.Config{
		AllowWrite:           false,
		AllowWriteCategories: []string{"exempt"},
		Categories:           map[string]tools.Category{"exempt": {Tools: []string{"WriteTool"}}},
	}

	t.Run("write-exempt tool is still removed by a later disabled filter", func(t *testing.T) {
		cfg := base
		cfg.DisabledCategories = []string{"exempt"}
		got := tools.ApplyFilters(specs, cfg)
		if len(got) != 0 {
			t.Errorf("write-exempt tool survived the disabled filter: %v", specNames(got))
		}
	})

	t.Run("write-exempt tool survives when nothing disables it", func(t *testing.T) {
		got := tools.ApplyFilters(specs, base)
		assertNames(t, got, "WriteTool")
	})
}

func TestInvalidRegexSkipped(t *testing.T) {
	logs := captureLogs(t)
	specs := []tools.ToolSpec{{Name: "RealTool"}, {Name: "OtherTool"}}
	got := tools.ApplyFilters(specs, tools.Config{
		EnabledTools:      []string{"RealTool"},
		EnabledToolsRegex: []string{"["},
	})
	assertNames(t, got, "RealTool")
	out := logs.String()
	if !strings.Contains(out, "level=WARN") || !strings.Contains(out, "invalid") {
		t.Errorf("invalid regex not logged; got %q", out)
	}
}

// TestCategoryMapsCoverAllTools pins the built-in category maps: 43 distinct
// tools, each exactly once, every domain ToolName constant present, and the
// per-category sizes from the brief.
func TestCategoryMapsCoverAllTools(t *testing.T) {
	counts := map[string]int{}
	for _, names := range tools.BuiltinCategoryTools {
		for _, name := range names {
			counts[name]++
		}
	}
	if len(counts) != 43 {
		t.Errorf("category maps hold %d distinct tools; want 43", len(counts))
	}
	for name, count := range counts {
		if count != 1 {
			t.Errorf("tool %s appears %d times across categories; want exactly once", name, count)
		}
	}

	domainTools := []string{
		// indices (8)
		indices.ToolNameListIndex, indices.ToolNameIndexMapping, indices.ToolNameSearchIndex,
		indices.ToolNameGetShards, indices.ToolNameGetIndexInfo, indices.ToolNameGetIndexStats,
		indices.ToolNameGetSegments, indices.ToolNameGetAllocation,
		// cluster (7)
		cluster.ToolNameGetClusterState, cluster.ToolNameGetNodes, cluster.ToolNameCatNodes,
		cluster.ToolNameGetNodesHotThreads, cluster.ToolNameGetLongRunningTasks,
		cluster.ToolNameGetQueryInsights, cluster.ToolNameListClusters,
		// core (2)
		core.ToolNameGenericOpenSearchAPI, core.ToolNamePPLQuery,
		// search (19)
		search.ToolNameGetQuerySet, search.ToolNameCreateQuerySet, search.ToolNameSampleQuerySet,
		search.ToolNameDeleteQuerySet, search.ToolNameGetExperiment, search.ToolNameCreateExperiment,
		search.ToolNameDeleteExperiment, search.ToolNameGetJudgmentList, search.ToolNameCreateJudgmentList,
		search.ToolNameCreateUBIJudgmentList, search.ToolNameCreateLLMJudgmentList,
		search.ToolNameDeleteJudgmentList, search.ToolNameCreateSearchConfiguration,
		search.ToolNameGetSearchConfiguration, search.ToolNameDeleteSearchConfiguration,
		search.ToolNameSearchQuerySets, search.ToolNameSearchSearchConfigurations,
		search.ToolNameSearchJudgments, search.ToolNameSearchExperiments,
		// agenticmemory (7)
		agenticmemory.ToolNameCreateAgenticMemorySession, agenticmemory.ToolNameAddAgenticMemories,
		agenticmemory.ToolNameGetAgenticMemory, agenticmemory.ToolNameUpdateAgenticMemory,
		agenticmemory.ToolNameDeleteAgenticMemoryByID, agenticmemory.ToolNameDeleteAgenticMemoryByQuery,
		agenticmemory.ToolNameSearchAgenticMemory,
	}
	if len(domainTools) != 43 {
		t.Fatalf("test lists %d domain tools; want 43", len(domainTools))
	}
	for _, name := range domainTools {
		if counts[name] != 1 {
			t.Errorf("domain tool %s appears %d times in category maps; want exactly once", name, counts[name])
		}
	}

	wantSizes := map[string]int{
		"core_tools": 16, "search_relevance": 19, "agentic_memory": 7,
		"observability": 1, "skills": 0, "analytics": 0,
	}
	for category, want := range wantSizes {
		if got := len(tools.BuiltinCategoryTools[category]); got != want {
			t.Errorf("category %s holds %d tools; want %d", category, got, want)
		}
	}
}
