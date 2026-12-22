package tools

import (
	"log/slog"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/agenticmemory"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/cluster"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/core"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/indices"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/search"
	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// Register wires every tool this build ships into the server. The registry is
// the one catalog: buildRegistry declares all 47 tools, ApplyFilters applies
// the visibility policy, the version gate drops tools the connected cluster
// cannot run, and each survivor gets its category stamped into the tool's
// _meta via CategoryStamp (last-wins across BuiltinCategoryTools and user
// categories) before the server takes it. This is the single call site
// mcpserver.New uses, so the tool list and the filtering policy have one home.
// onWriteBlocked is the metric callback GenericApi's runtime write gate
// invokes; nil is safe — counting the block is the caller's choice. cfg
// carries the policy and each domain's typed configuration block. version is
// the probed cluster version; nil (probe failed) skips the gate — fail-open.
func Register(s *mcpgo.MCPServer, c *client.Client, cfg Config, onWriteBlocked func(string), version *client.Version) {
	filtered := ApplyFilters(buildRegistry(c, cfg, onWriteBlocked), cfg)
	before := len(filtered)
	filtered = applyVersionGate(filtered, version)
	if dropped := before - len(filtered); dropped > 0 {
		slog.Info("version gate: dropped tools below the cluster version", "dropped", dropped, "cluster", version.String())
	}
	for _, spec := range filtered {
		tool, handler := spec.NewTool()
		if category := CategoryStamp(spec.Name, cfg); category != "" {
			if tool.Meta == nil {
				tool.Meta = &mcp.Meta{}
			}
			if tool.Meta.AdditionalFields == nil {
				tool.Meta.AdditionalFields = map[string]any{}
			}
			tool.Meta.AdditionalFields["category"] = category
		}
		s.AddTool(tool, handler)
	}
}

// buildRegistry is the catalog: every tool this build ships, with the
// metadata the filter pipeline needs. Categories resolve from
// BuiltinCategoryTools at stamp time (see CategoryStamp); the
// WriteOnly/BypassWrite flags mirror Python's http_methods classification
// (the write filter drops WriteOnly tools unless they bypass it). The table
// is data — one uniform entry per tool, grouped by category.
func buildRegistry(c *client.Client, cfg Config, onWriteBlocked func(string)) []ToolSpec {
	// The domains have three constructor shapes; these binders turn a domain
	// constructor into the zero-argument factory ToolSpec.NewTool wants, so
	// each entry below reads as name + flags + constructor.
	bindClient := func(f func(*client.Client) (mcp.Tool, mcpgo.ToolHandlerFunc)) func() (mcp.Tool, mcpgo.ToolHandlerFunc) {
		return func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return f(c) }
	}
	bindIndices := func(f func(*client.Client, indices.Config) (mcp.Tool, mcpgo.ToolHandlerFunc)) func() (mcp.Tool, mcpgo.ToolHandlerFunc) {
		return func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return f(c, cfg.Indices) }
	}
	bindMemory := func(f func(*client.Client, agenticmemory.Config) (mcp.Tool, mcpgo.ToolHandlerFunc)) func() (mcp.Tool, mcpgo.ToolHandlerFunc) {
		return func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return f(c, cfg.AgenticMemory) }
	}

	return []ToolSpec{
		// core_tools — indices domain: eleven reads, of which seven are in the
		// category (ListIndex, IndexMapping, SearchIndex, GetShards, Count,
		// Explain, Msearch) and four (GetIndexInfo, GetIndexStats, GetSegments,
		// GetAllocation) are registered but uncategorized, as in Python.
		// IndexMapping and SearchIndex carry no MinVersion: Python has no
		// min_version for them either, so they stay ungated. Count, Explain and
		// Msearch are the generated core tools (spec 2026-12-22-core-tools-parity).
		//
		// GetShardsTool is a deliberate deviation from the Python registry:
		// Python's GetShardsTool entry (tools.py:1012-1019) has NO min_version
		// key, and is_tool_compatible defaults a missing min_version to 0.0.0
		// (utils.py:33), so Python effectively leaves it ungated for every real
		// cluster. We gate it at 1.0.0 — the smallest version this server
		// supports — purely for uniformity with the other indices reads; the two
		// agree on every real cluster (there is no pre-1.0.0 OpenSearch). The
		// gap is paper-only and pinned by TestRegistryMinVersions.
		{Name: indices.ToolNameListIndex, MinVersion: client.Version{Major: 1, Minor: 0, Patch: 0}, NewTool: bindIndices(indices.NewListIndex)},
		{Name: indices.ToolNameIndexMapping, MinVersion: client.Version{}, NewTool: bindIndices(indices.NewIndexMapping)},
		{Name: indices.ToolNameSearchIndex, MinVersion: client.Version{}, NewTool: bindIndices(indices.NewSearchIndex)},
		{Name: indices.ToolNameGetShards, MinVersion: client.Version{Major: 1, Minor: 0, Patch: 0}, NewTool: bindIndices(indices.NewGetShards)},
		{Name: indices.ToolNameGetIndexInfo, MinVersion: client.Version{Major: 1, Minor: 0, Patch: 0}, NewTool: bindIndices(indices.NewGetIndexInfo)},
		{Name: indices.ToolNameGetIndexStats, MinVersion: client.Version{Major: 1, Minor: 0, Patch: 0}, NewTool: bindIndices(indices.NewGetIndexStats)},
		{Name: indices.ToolNameGetSegments, MinVersion: client.Version{Major: 1, Minor: 0, Patch: 0}, NewTool: bindIndices(indices.NewGetSegments)},
		{Name: indices.ToolNameGetAllocation, MinVersion: client.Version{Major: 1, Minor: 0, Patch: 0}, NewTool: bindIndices(indices.NewGetAllocation)},
		{Name: indices.ToolNameCount, MinVersion: client.Version{Major: 1, Minor: 0, Patch: 0}, NewTool: bindIndices(indices.NewCount)},
		{Name: indices.ToolNameExplain, MinVersion: client.Version{Major: 1, Minor: 0, Patch: 0}, NewTool: bindIndices(indices.NewExplain)},
		{Name: indices.ToolNameMsearch, MinVersion: client.Version{Major: 1, Minor: 0, Patch: 0}, NewTool: bindIndices(indices.NewMsearch)},
		// core_tools — cluster domain: eight reads. ClusterHealth is the
		// generated core tool and IS in core_tools; the other seven (GetClusterState,
		// GetNodes, CatNodes, GetNodesHotThreads, GetLongRunningTasks,
		// GetQueryInsights, ListClusters) are registered but uncategorized, as in
		// Python. ListClusters carries no MinVersion, matching Python's
		// no-min_version entry for it.
		{Name: cluster.ToolNameGetClusterState, MinVersion: client.Version{Major: 1, Minor: 0, Patch: 0}, NewTool: bindClient(cluster.NewGetClusterState)},
		{Name: cluster.ToolNameGetNodes, MinVersion: client.Version{Major: 1, Minor: 0, Patch: 0}, NewTool: bindClient(cluster.NewGetNodes)},
		{Name: cluster.ToolNameCatNodes, MinVersion: client.Version{Major: 1, Minor: 0, Patch: 0}, NewTool: bindClient(cluster.NewCatNodes)},
		{Name: cluster.ToolNameGetNodesHotThreads, MinVersion: client.Version{Major: 1, Minor: 0, Patch: 0}, NewTool: bindClient(cluster.NewGetNodesHotThreads)},
		{Name: cluster.ToolNameGetLongRunningTasks, MinVersion: client.Version{Major: 1, Minor: 0, Patch: 0}, NewTool: bindClient(cluster.NewGetLongRunningTasks)},
		{Name: cluster.ToolNameGetQueryInsights, MinVersion: client.Version{Major: 2, Minor: 12, Patch: 0}, NewTool: bindClient(cluster.NewGetQueryInsights)},
		{Name: cluster.ToolNameListClusters, MinVersion: client.Version{}, NewTool: bindClient(cluster.NewListClusters)},
		{Name: cluster.ToolNameClusterHealth, MinVersion: client.Version{Major: 1, Minor: 0, Patch: 0}, NewTool: bindClient(cluster.NewClusterHealth)},
		// core_tools — the generic API passthrough is a read in the registry;
		// its write gate is runtime (allowWrite + the blocked-write callback).
		{Name: core.ToolNameGenericOpenSearchAPI, MinVersion: client.Version{Major: 1, Minor: 0, Patch: 0}, NewTool: func() (mcp.Tool, mcpgo.ToolHandlerFunc) {
			return core.NewGenericOpenSearchAPI(c, cfg.AllowWrite, onWriteBlocked)
		}},
		// search_relevance: 8 reads, 11 write-only. The 3.1.0 gate matches
		// the handlers' CheckVersion literals; the four Search* tools are
		// 3.5.0 (search-with-query-sets era).
		{Name: search.ToolNameGetQuerySet, MinVersion: client.Version{Major: 3, Minor: 1, Patch: 0}, NewTool: bindClient(search.NewGetQuerySet)},
		{Name: search.ToolNameCreateQuerySet, WriteOnly: true, MinVersion: client.Version{Major: 3, Minor: 1, Patch: 0}, NewTool: bindClient(search.NewCreateQuerySet)},
		{Name: search.ToolNameSampleQuerySet, WriteOnly: true, MinVersion: client.Version{Major: 3, Minor: 1, Patch: 0}, NewTool: bindClient(search.NewSampleQuerySet)},
		{Name: search.ToolNameDeleteQuerySet, WriteOnly: true, MinVersion: client.Version{Major: 3, Minor: 1, Patch: 0}, NewTool: bindClient(search.NewDeleteQuerySet)},
		{Name: search.ToolNameGetExperiment, MinVersion: client.Version{Major: 3, Minor: 1, Patch: 0}, NewTool: bindClient(search.NewGetExperiment)},
		{Name: search.ToolNameCreateExperiment, WriteOnly: true, MinVersion: client.Version{Major: 3, Minor: 1, Patch: 0}, NewTool: bindClient(search.NewCreateExperiment)},
		{Name: search.ToolNameDeleteExperiment, WriteOnly: true, MinVersion: client.Version{Major: 3, Minor: 1, Patch: 0}, NewTool: bindClient(search.NewDeleteExperiment)},
		{Name: search.ToolNameGetJudgmentList, MinVersion: client.Version{Major: 3, Minor: 1, Patch: 0}, NewTool: bindClient(search.NewGetJudgmentList)},
		{Name: search.ToolNameCreateJudgmentList, WriteOnly: true, MinVersion: client.Version{Major: 3, Minor: 1, Patch: 0}, NewTool: bindClient(search.NewCreateJudgmentList)},
		{Name: search.ToolNameCreateUBIJudgmentList, WriteOnly: true, MinVersion: client.Version{Major: 3, Minor: 1, Patch: 0}, NewTool: bindClient(search.NewCreateUBIJudgmentList)},
		{Name: search.ToolNameCreateLLMJudgmentList, WriteOnly: true, MinVersion: client.Version{Major: 3, Minor: 1, Patch: 0}, NewTool: bindClient(search.NewCreateLLMJudgmentList)},
		{Name: search.ToolNameDeleteJudgmentList, WriteOnly: true, MinVersion: client.Version{Major: 3, Minor: 1, Patch: 0}, NewTool: bindClient(search.NewDeleteJudgmentList)},
		{Name: search.ToolNameCreateSearchConfiguration, WriteOnly: true, MinVersion: client.Version{Major: 3, Minor: 1, Patch: 0}, NewTool: bindClient(search.NewCreateSearchConfiguration)},
		{Name: search.ToolNameGetSearchConfiguration, MinVersion: client.Version{Major: 3, Minor: 1, Patch: 0}, NewTool: bindClient(search.NewGetSearchConfiguration)},
		{Name: search.ToolNameDeleteSearchConfiguration, WriteOnly: true, MinVersion: client.Version{Major: 3, Minor: 1, Patch: 0}, NewTool: bindClient(search.NewDeleteSearchConfiguration)},
		{Name: search.ToolNameSearchQuerySets, MinVersion: client.Version{Major: 3, Minor: 5, Patch: 0}, NewTool: bindClient(search.NewSearchQuerySets)},
		{Name: search.ToolNameSearchSearchConfigurations, MinVersion: client.Version{Major: 3, Minor: 5, Patch: 0}, NewTool: bindClient(search.NewSearchSearchConfigurations)},
		{Name: search.ToolNameSearchJudgments, MinVersion: client.Version{Major: 3, Minor: 5, Patch: 0}, NewTool: bindClient(search.NewSearchJudgments)},
		{Name: search.ToolNameSearchExperiments, MinVersion: client.Version{Major: 3, Minor: 5, Patch: 0}, NewTool: bindClient(search.NewSearchExperiments)},
		// agentic_memory: 2 reads, 5 write-only. All seven are 3.3.0, the
		// version that introduced the agentic-memory APIs.
		{Name: agenticmemory.ToolNameCreateAgenticMemorySession, WriteOnly: true, MinVersion: client.Version{Major: 3, Minor: 3, Patch: 0}, NewTool: bindMemory(agenticmemory.NewCreateAgenticMemorySession)},
		{Name: agenticmemory.ToolNameAddAgenticMemories, WriteOnly: true, MinVersion: client.Version{Major: 3, Minor: 3, Patch: 0}, NewTool: bindMemory(agenticmemory.NewAddAgenticMemories)},
		{Name: agenticmemory.ToolNameGetAgenticMemory, MinVersion: client.Version{Major: 3, Minor: 3, Patch: 0}, NewTool: bindMemory(agenticmemory.NewGetAgenticMemory)},
		{Name: agenticmemory.ToolNameUpdateAgenticMemory, WriteOnly: true, MinVersion: client.Version{Major: 3, Minor: 3, Patch: 0}, NewTool: bindMemory(agenticmemory.NewUpdateAgenticMemory)},
		{Name: agenticmemory.ToolNameDeleteAgenticMemoryByID, WriteOnly: true, MinVersion: client.Version{Major: 3, Minor: 3, Patch: 0}, NewTool: bindMemory(agenticmemory.NewDeleteAgenticMemoryByID)},
		{Name: agenticmemory.ToolNameDeleteAgenticMemoryByQuery, WriteOnly: true, MinVersion: client.Version{Major: 3, Minor: 3, Patch: 0}, NewTool: bindMemory(agenticmemory.NewDeleteAgenticMemoryByQuery)},
		{Name: agenticmemory.ToolNameSearchAgenticMemory, MinVersion: client.Version{Major: 3, Minor: 3, Patch: 0}, NewTool: bindMemory(agenticmemory.NewSearchAgenticMemory)},
		// observability: PPLQuery is POST-only but Python marks it
		// bypass_write_filter, so it survives the write filter.
		{Name: core.ToolNamePPLQuery, WriteOnly: true, BypassWrite: true, MinVersion: client.Version{Major: 2, Minor: 0, Patch: 0}, NewTool: bindClient(core.NewPPLQuery)},
	}
}
