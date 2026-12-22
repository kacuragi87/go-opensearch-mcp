package tools

import (
	"testing"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
)

// TestRegistryMinVersions pins every buildRegistry entry's MinVersion against
// the table lifted from the handlers' per-call CheckVersion literals, which
// mirror Python's TOOL_REGISTRY min_version. The zero trio carries no gate,
// matching Python's no-min_version trio: a zero client.Version means "no
// gate". The NewTool closures capture the nil client and are never invoked;
// only the MinVersion field is read.
func TestRegistryMinVersions(t *testing.T) {
	specs := buildRegistry(nil, Config{}, nil)

	want := map[string]client.Version{}
	for _, group := range []struct {
		min   client.Version
		tools []string
	}{
		// Zero: no gate. Python has no min_version for these three either.
		{client.Version{}, []string{"IndexMappingTool", "SearchIndexTool", "ListClustersTool"}},
		{client.Version{Major: 1, Minor: 0, Patch: 0}, []string{
			"ListIndexTool", "GetShardsTool", "GetIndexInfoTool", "GetIndexStatsTool",
			"GetSegmentsTool", "GetAllocationTool", "GetClusterStateTool", "GetNodesTool",
			"CatNodesTool", "GetNodesHotThreadsTool", "GetLongRunningTasksTool",
			"GenericOpenSearchApiTool",
			// The four generated core tools (spec 2026-12-22-core-tools-parity):
			// Python's x-version-added is 1.0 for all of them.
			"ClusterHealthTool", "CountTool", "ExplainTool", "MsearchTool",
		}},
		// GetShardsTool is the one entry above that Python leaves ungated:
		// its TOOL_REGISTRY entry has no min_version (tools.py:1012-1019), and
		// is_tool_compatible defaults a missing min_version to 0.0.0
		// (utils.py:33). We gate it at 1.0.0 — the smallest version this server
		// supports — for uniformity with the other indices reads; the two agree on
		// every real cluster. Paper-only deviation, pinned here deliberately.
		{client.Version{Major: 2, Minor: 0, Patch: 0}, []string{"PPLQueryTool"}},
		{client.Version{Major: 2, Minor: 12, Patch: 0}, []string{"GetQueryInsightsTool"}},
		{client.Version{Major: 3, Minor: 1, Patch: 0}, []string{
			"GetQuerySetTool", "CreateQuerySetTool", "SampleQuerySetTool", "DeleteQuerySetTool",
			"GetExperimentTool", "CreateExperimentTool", "DeleteExperimentTool",
			"GetJudgmentListTool", "CreateJudgmentListTool", "CreateUBIJudgmentListTool",
			"CreateLLMJudgmentListTool", "DeleteJudgmentListTool",
			"CreateSearchConfigurationTool", "GetSearchConfigurationTool", "DeleteSearchConfigurationTool",
		}},
		{client.Version{Major: 3, Minor: 3, Patch: 0}, []string{
			"CreateAgenticMemorySessionTool", "AddAgenticMemoriesTool", "GetAgenticMemoryTool",
			"UpdateAgenticMemoryTool", "DeleteAgenticMemoryByIDTool", "DeleteAgenticMemoryByQueryTool",
			"SearchAgenticMemoryTool",
		}},
		{client.Version{Major: 3, Minor: 5, Patch: 0}, []string{
			"SearchQuerySetsTool", "SearchSearchConfigurationsTool", "SearchJudgmentsTool",
			"SearchExperimentsTool",
		}},
	} {
		for _, name := range group.tools {
			want[name] = group.min
		}
	}

	if len(specs) != len(want) {
		t.Errorf("buildRegistry returned %d specs, the table has %d", len(specs), len(want))
	}
	seen := make(map[string]bool, len(want))
	for _, spec := range specs {
		wantMin, ok := want[spec.Name]
		if !ok {
			t.Errorf("registry entry %q is not in the MinVersion table", spec.Name)
			continue
		}
		if spec.MinVersion != wantMin {
			t.Errorf("%s MinVersion = %v, want %v", spec.Name, spec.MinVersion, wantMin)
		}
		seen[spec.Name] = true
	}
	for name := range want {
		if !seen[name] {
			t.Errorf("MinVersion table lists %q but buildRegistry has no entry for it", name)
		}
	}
}
