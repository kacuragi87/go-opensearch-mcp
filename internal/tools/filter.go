package tools

import (
	"log/slog"
	"regexp"
	"strings"
)

// BuiltinCategoryTools is the built-in category → tool-name map: the Go port of
// Python's BUILTIN_CATEGORY_TOOLS, restricted to the tools this server has.
// 'skills' is empty — none of Python's skills tools are ported (for example
// LogPatternAnalysisTool). 'analytics' is empty because Python's analytics is
// a superset (observability ∪ skills) that includes PPLQueryTool, while this
// port stamps each tool with exactly one category, so PPLQueryTool cannot also
// be analytics. User-defined categories (Config.Categories) merge on top at
// resolution time. Exported so the external test package can verify coverage.
var BuiltinCategoryTools = map[string][]string{
	"core_tools": {
		"ListIndexTool", "IndexMappingTool", "SearchIndexTool", "GetShardsTool",
		"GetIndexInfoTool", "GetIndexStatsTool", "GetSegmentsTool", "GetAllocationTool",
		"GetClusterStateTool", "GetNodesTool", "CatNodesTool", "GetNodesHotThreadsTool",
		"GetLongRunningTasksTool", "GetQueryInsightsTool", "ListClustersTool",
		"GenericOpenSearchApiTool",
	},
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
	"observability": {"PPLQueryTool"},
	"skills":        {}, // LogPatternAnalysisTool not ported
	"analytics":     {}, // Python: observability + skills; one-category-per-tool stamping here keeps PPLQueryTool out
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
