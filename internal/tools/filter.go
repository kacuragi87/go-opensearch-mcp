package tools

import (
	"log/slog"
	"regexp"
	"sort"
	"strings"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
)

var builtinObservabilityTools = []string{"PPLQueryTool"}
var builtinSkillsTools = []string{} // none of Python's skills tools ported

// BuiltinCategoryTools is the built-in category → tool-name map: the Go port of
// Python's BUILTIN_CATEGORY_TOOLS, restricted to the tools this server has.
// 'memory' and 'skills' are present but EMPTY because their tools are not
// ported (memory needs AWS integration; the skills tools were not ported) —
// Python keeps the category names, so the port keeps them too. Category
// membership may overlap: 'analytics' is the observability ∪ skills superset,
// so PPLQueryTool belongs to both observability and analytics; stamping
// resolves such overlaps last-wins via CategoryStamp. User-defined categories
// (Config.Categories) merge on top at resolution time. Exported so the external
// test package can verify coverage.
var BuiltinCategoryTools = map[string][]string{
	"core_tools": {
		"ListIndexTool", "IndexMappingTool", "SearchIndexTool", "GetShardsTool",
		"ClusterHealthTool", "CountTool", "ExplainTool", "MsearchTool",
		"GenericOpenSearchApiTool",
	},
	"memory": {},
	"search_relevance": {
		"GetQuerySetTool", "CreateQuerySetTool", "SampleQuerySetTool", "DeleteQuerySetTool",
		"GetExperimentTool", "CreateExperimentTool", "DeleteExperimentTool",
		"GetJudgmentListTool", "CreateJudgmentListTool", "CreateUBIJudgmentListTool",
		"CreateLLMJudgmentListTool", "DeleteJudgmentListTool",
		"CreateSearchConfigurationTool", "GetSearchConfigurationTool", "DeleteSearchConfigurationTool",
		"SearchQuerySetsTool", "SearchSearchConfigurationsTool", "SearchJudgmentsTool",
		"SearchExperimentsTool",
	},
	"agentic_memory": {
		"CreateAgenticMemorySessionTool", "AddAgenticMemoriesTool", "GetAgenticMemoryTool",
		"UpdateAgenticMemoryTool", "DeleteAgenticMemoryByIDTool", "DeleteAgenticMemoryByQueryTool",
		"SearchAgenticMemoryTool",
	},
	"observability": builtinObservabilityTools,
	"skills":        builtinSkillsTools,
	"analytics":     append(append([]string{}, builtinObservabilityTools...), builtinSkillsTools...),
}

// builtinCategoryOrder is Python's BUILTIN_CATEGORY_TOOLS iteration order, in
// full (memory included — it is an empty built-in here, but Python lists it, and
// the order decides last-wins stamping). Stamping is last-wins over this order,
// then user categories alphabetically — Go maps have no insertion order, and
// Python's merged dict appends user categories after built-ins.
var builtinCategoryOrder = []string{
	"core_tools", "memory", "search_relevance", "agentic_memory", "observability", "skills", "analytics",
}

// CategoryStamp resolves the _meta.category for a tool name: the LAST
// category whose membership contains it (Python's last-wins tool_to_category
// comprehension). Built-in categories in builtinCategoryOrder, then user
// categories sorted alphabetically. Membership is case-insensitive on tool
// names, consistent with the filters. "" when no category contains the name.
func CategoryStamp(name string, cfg Config) string {
	stamp := ""
	for _, category := range builtinCategoryOrder {
		if containsToolName(BuiltinCategoryTools[category], name) {
			stamp = category
		}
	}
	userCategories := make([]string, 0, len(cfg.Categories))
	for category := range cfg.Categories {
		userCategories = append(userCategories, category)
	}
	sort.Strings(userCategories)
	for _, category := range userCategories {
		if containsToolName(cfg.Categories[category].Tools, name) {
			stamp = category
		}
	}
	return stamp
}

// containsToolName reports whether names contains tool, case-insensitively
// (the filters match tool names case-insensitively; Python lowercases).
func containsToolName(names []string, tool string) bool {
	for _, name := range names {
		if strings.EqualFold(name, tool) {
			return true
		}
	}
	return false
}

// ApplyFilters applies the tool-visibility policy to a spec list, in Python's
// process_tool_filter order: write filter, then enabled filter, then disabled
// filter (disabled wins). Tool-name matching is case-insensitive (Python
// lowercases); category membership resolves through BuiltinCategoryTools
// merged with user-defined categories. Unknown filter entries are logged via
// slog.Warn and ignored — never an error.
func ApplyFilters(specs []ToolSpec, cfg Config) []ToolSpec {
	if !cfg.AllowWrite {
		specs = applyWriteFilter(specs, cfg)
	}
	// A non-nil EnabledCategories pointer is a source even when empty: an
	// explicit empty list means "no categories at all" (see Config).
	if len(cfg.EnabledTools) > 0 || cfg.EnabledCategories != nil || len(cfg.EnabledToolsRegex) > 0 {
		specs = applyEnabledFilter(specs, cfg)
	}
	if len(cfg.DisabledTools) > 0 || len(cfg.DisabledCategories) > 0 || len(cfg.DisabledToolsRegex) > 0 {
		specs = applyDisabledFilter(specs, cfg)
	}
	return specs
}

// applyVersionGate drops specs whose MinVersion exceeds the cluster version
// (Python's registration-time list filter). A nil version — the startup probe
// failed or was never run — returns the specs unchanged: fail-open, so an
// unreachable cluster still serves the full catalog and the per-call
// CheckVersion remains as defense. A zero MinVersion is no gate and the tool
// never drops, however old the cluster.
func applyVersionGate(specs []ToolSpec, version *client.Version) []ToolSpec {
	if version == nil {
		return specs
	}
	kept := make([]ToolSpec, 0, len(specs))
	for _, spec := range specs {
		if spec.MinVersion != (client.Version{}) && version.Less(spec.MinVersion) {
			continue
		}
		kept = append(kept, spec)
	}
	return kept
}

// applyWriteFilter drops write-only tools unless they bypass the filter or
// belong to a category named in AllowWriteCategories (Python apply_write_filter).
func applyWriteFilter(specs []ToolSpec, cfg Config) []ToolSpec {
	exempt := map[string]bool{}
	for _, category := range cfg.AllowWriteCategories {
		for _, name := range categoryTools(cfg.Categories, category) {
			exempt[strings.ToLower(name)] = true
		}
	}
	kept := make([]ToolSpec, 0, len(specs))
	for _, spec := range specs {
		if spec.WriteOnly && !spec.BypassWrite && !exempt[strings.ToLower(spec.Name)] {
			continue
		}
		kept = append(kept, spec)
	}
	return kept
}

func applyEnabledFilter(specs []ToolSpec, cfg Config) []ToolSpec {
	enabled := map[string]bool{}
	for _, name := range cfg.EnabledTools {
		addKnownName(enabled, specs, name, "enabled_tools")
	}
	if cfg.EnabledCategories != nil {
		for _, category := range *cfg.EnabledCategories {
			for _, name := range categoryTools(cfg.Categories, category) {
				addKnownName(enabled, specs, name, "enabled_categories")
			}
		}
	}
	for _, pattern := range cfg.EnabledToolsRegex {
		addRegexMatches(enabled, specs, pattern, "enabled_tools_regex")
	}
	return keepInSet(specs, enabled)
}

func applyDisabledFilter(specs []ToolSpec, cfg Config) []ToolSpec {
	disabled := map[string]bool{}
	for _, name := range cfg.DisabledTools {
		addKnownName(disabled, specs, name, "disabled_tools")
	}
	for _, category := range cfg.DisabledCategories {
		for _, name := range categoryTools(cfg.Categories, category) {
			addKnownName(disabled, specs, name, "disabled_categories")
		}
	}
	for _, pattern := range cfg.DisabledToolsRegex {
		addRegexMatches(disabled, specs, pattern, "disabled_tools_regex")
	}
	return dropInSet(specs, disabled)
}

// categoryTools resolves a category name to its tool names. A user-defined
// category wins over a built-in of the same name (Python dict.update parity);
// unknown categories are logged and resolve to nothing.
func categoryTools(userCategories map[string]Category, name string) []string {
	if category, ok := userCategories[name]; ok {
		return category.Tools
	}
	if names, ok := BuiltinCategoryTools[name]; ok {
		return names
	}
	slog.Warn("category not found in tool categories", "category", name)
	return nil
}

// addKnownName adds a filter tool name to the set when it matches a spec
// (case-insensitive, stored lowercased). Unknown names are logged and ignored
// (Python validate_tools parity).
func addKnownName(set map[string]bool, specs []ToolSpec, name, source string) {
	for _, spec := range specs {
		if strings.EqualFold(spec.Name, name) {
			set[strings.ToLower(spec.Name)] = true
			return
		}
	}
	slog.Warn("ignoring unknown tool in filter", "source", source, "tool", name)
}

// addRegexMatches adds every spec name matching the pattern to the set.
// An invalid pattern is logged and skipped — config validation already
// rejects bad patterns at startup, this is the defensive path.
func addRegexMatches(set map[string]bool, specs []ToolSpec, pattern, source string) {
	re, err := compileNameRegex(pattern)
	if err != nil {
		slog.Warn("invalid regex in filter", "source", source, "pattern", pattern, "error", err)
		return
	}
	for _, spec := range specs {
		if re.MatchString(spec.Name) {
			set[strings.ToLower(spec.Name)] = true
		}
	}
}

// compileNameRegex compiles a filter regex with Python's re.match semantics:
// anchored at the start of the tool name and case-insensitive. A pattern that
// already starts with '^' compiles fine with the extra anchor.
func compileNameRegex(pattern string) (*regexp.Regexp, error) {
	return regexp.Compile(`(?i)^` + pattern)
}

func keepInSet(specs []ToolSpec, set map[string]bool) []ToolSpec {
	kept := make([]ToolSpec, 0, len(specs))
	for _, spec := range specs {
		if set[strings.ToLower(spec.Name)] {
			kept = append(kept, spec)
		}
	}
	return kept
}

func dropInSet(specs []ToolSpec, set map[string]bool) []ToolSpec {
	kept := make([]ToolSpec, 0, len(specs))
	for _, spec := range specs {
		if !set[strings.ToLower(spec.Name)] {
			kept = append(kept, spec)
		}
	}
	return kept
}
