package tools

import (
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
// the one catalog: buildRegistry declares all 43 tools, ApplyFilters applies
// the visibility policy, and each survivor gets its category stamped into the
// tool's _meta before the server takes it. This is the single call site
// mcpserver.New uses, so the tool list and the filtering policy have one home.
// onWriteBlocked is the metric callback GenericApi's runtime write gate
// invokes; nil is safe — counting the block is the caller's choice. cfg
// carries the policy and each domain's typed configuration block.
func Register(s *mcpgo.MCPServer, c *client.Client, cfg Config, onWriteBlocked func(string)) {
	for _, spec := range ApplyFilters(buildRegistry(c, cfg, onWriteBlocked), cfg) {
		tool, handler := spec.NewTool()
		if spec.Category != "" {
			if tool.Meta == nil {
				tool.Meta = &mcp.Meta{}
			}
			if tool.Meta.AdditionalFields == nil {
				tool.Meta.AdditionalFields = map[string]any{}
			}
			tool.Meta.AdditionalFields["category"] = spec.Category
		}
		s.AddTool(tool, handler)
	}
}

// buildRegistry is the catalog: every tool this build ships, with the
// metadata the filter pipeline needs. The category strings match
// BuiltinCategoryTools exactly; the WriteOnly/BypassWrite flags mirror
// Python's http_methods classification (the write filter drops WriteOnly
// tools unless they bypass it). The table is data — one uniform entry per
// tool, grouped by category.
func buildRegistry(c *client.Client, cfg Config, onWriteBlocked func(string)) []ToolSpec {
	// The domains have three constructor shapes; these binders turn a domain
	// constructor into the zero-argument factory ToolSpec.NewTool wants, so
	// each entry below reads as name + category + flags + constructor.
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
		// core_tools — indices domain: eight reads.
		{Name: indices.ToolNameListIndex, Category: "core_tools", NewTool: bindIndices(indices.NewListIndex)},
		{Name: indices.ToolNameIndexMapping, Category: "core_tools", NewTool: bindIndices(indices.NewIndexMapping)},
		{Name: indices.ToolNameSearchIndex, Category: "core_tools", NewTool: bindIndices(indices.NewSearchIndex)},
		{Name: indices.ToolNameGetShards, Category: "core_tools", NewTool: bindIndices(indices.NewGetShards)},
		{Name: indices.ToolNameGetIndexInfo, Category: "core_tools", NewTool: bindIndices(indices.NewGetIndexInfo)},
		{Name: indices.ToolNameGetIndexStats, Category: "core_tools", NewTool: bindIndices(indices.NewGetIndexStats)},
		{Name: indices.ToolNameGetSegments, Category: "core_tools", NewTool: bindIndices(indices.NewGetSegments)},
		{Name: indices.ToolNameGetAllocation, Category: "core_tools", NewTool: bindIndices(indices.NewGetAllocation)},
		// core_tools — cluster domain: seven reads.
		{Name: cluster.ToolNameGetClusterState, Category: "core_tools", NewTool: bindClient(cluster.NewGetClusterState)},
		{Name: cluster.ToolNameGetNodes, Category: "core_tools", NewTool: bindClient(cluster.NewGetNodes)},
		{Name: cluster.ToolNameCatNodes, Category: "core_tools", NewTool: bindClient(cluster.NewCatNodes)},
		{Name: cluster.ToolNameGetNodesHotThreads, Category: "core_tools", NewTool: bindClient(cluster.NewGetNodesHotThreads)},
		{Name: cluster.ToolNameGetLongRunningTasks, Category: "core_tools", NewTool: bindClient(cluster.NewGetLongRunningTasks)},
		{Name: cluster.ToolNameGetQueryInsights, Category: "core_tools", NewTool: bindClient(cluster.NewGetQueryInsights)},
		{Name: cluster.ToolNameListClusters, Category: "core_tools", NewTool: bindClient(cluster.NewListClusters)},
		// core_tools — the generic API passthrough is a read in the registry;
		// its write gate is runtime (allowWrite + the blocked-write callback).
		{Name: core.ToolNameGenericOpenSearchAPI, Category: "core_tools", NewTool: func() (mcp.Tool, mcpgo.ToolHandlerFunc) {
			return core.NewGenericOpenSearchAPI(c, cfg.AllowWrite, onWriteBlocked)
		}},
		// search_relevance: 8 reads, 11 write-only.
		{Name: search.ToolNameGetQuerySet, Category: "search_relevance", NewTool: bindClient(search.NewGetQuerySet)},
		{Name: search.ToolNameCreateQuerySet, Category: "search_relevance", WriteOnly: true, NewTool: bindClient(search.NewCreateQuerySet)},
		{Name: search.ToolNameSampleQuerySet, Category: "search_relevance", WriteOnly: true, NewTool: bindClient(search.NewSampleQuerySet)},
		{Name: search.ToolNameDeleteQuerySet, Category: "search_relevance", WriteOnly: true, NewTool: bindClient(search.NewDeleteQuerySet)},
		{Name: search.ToolNameGetExperiment, Category: "search_relevance", NewTool: bindClient(search.NewGetExperiment)},
		{Name: search.ToolNameCreateExperiment, Category: "search_relevance", WriteOnly: true, NewTool: bindClient(search.NewCreateExperiment)},
		{Name: search.ToolNameDeleteExperiment, Category: "search_relevance", WriteOnly: true, NewTool: bindClient(search.NewDeleteExperiment)},
		{Name: search.ToolNameGetJudgmentList, Category: "search_relevance", NewTool: bindClient(search.NewGetJudgmentList)},
		{Name: search.ToolNameCreateJudgmentList, Category: "search_relevance", WriteOnly: true, NewTool: bindClient(search.NewCreateJudgmentList)},
		{Name: search.ToolNameCreateUBIJudgmentList, Category: "search_relevance", WriteOnly: true, NewTool: bindClient(search.NewCreateUBIJudgmentList)},
		{Name: search.ToolNameCreateLLMJudgmentList, Category: "search_relevance", WriteOnly: true, NewTool: bindClient(search.NewCreateLLMJudgmentList)},
		{Name: search.ToolNameDeleteJudgmentList, Category: "search_relevance", WriteOnly: true, NewTool: bindClient(search.NewDeleteJudgmentList)},
		{Name: search.ToolNameCreateSearchConfiguration, Category: "search_relevance", WriteOnly: true, NewTool: bindClient(search.NewCreateSearchConfiguration)},
		{Name: search.ToolNameGetSearchConfiguration, Category: "search_relevance", NewTool: bindClient(search.NewGetSearchConfiguration)},
		{Name: search.ToolNameDeleteSearchConfiguration, Category: "search_relevance", WriteOnly: true, NewTool: bindClient(search.NewDeleteSearchConfiguration)},
		{Name: search.ToolNameSearchQuerySets, Category: "search_relevance", NewTool: bindClient(search.NewSearchQuerySets)},
		{Name: search.ToolNameSearchSearchConfigurations, Category: "search_relevance", NewTool: bindClient(search.NewSearchSearchConfigurations)},
		{Name: search.ToolNameSearchJudgments, Category: "search_relevance", NewTool: bindClient(search.NewSearchJudgments)},
		{Name: search.ToolNameSearchExperiments, Category: "search_relevance", NewTool: bindClient(search.NewSearchExperiments)},
		// agentic_memory: 2 reads, 5 write-only.
		{Name: agenticmemory.ToolNameCreateAgenticMemorySession, Category: "agentic_memory", WriteOnly: true, NewTool: bindMemory(agenticmemory.NewCreateAgenticMemorySession)},
		{Name: agenticmemory.ToolNameAddAgenticMemories, Category: "agentic_memory", WriteOnly: true, NewTool: bindMemory(agenticmemory.NewAddAgenticMemories)},
		{Name: agenticmemory.ToolNameGetAgenticMemory, Category: "agentic_memory", NewTool: bindMemory(agenticmemory.NewGetAgenticMemory)},
		{Name: agenticmemory.ToolNameUpdateAgenticMemory, Category: "agentic_memory", WriteOnly: true, NewTool: bindMemory(agenticmemory.NewUpdateAgenticMemory)},
		{Name: agenticmemory.ToolNameDeleteAgenticMemoryByID, Category: "agentic_memory", WriteOnly: true, NewTool: bindMemory(agenticmemory.NewDeleteAgenticMemoryByID)},
		{Name: agenticmemory.ToolNameDeleteAgenticMemoryByQuery, Category: "agentic_memory", WriteOnly: true, NewTool: bindMemory(agenticmemory.NewDeleteAgenticMemoryByQuery)},
		{Name: agenticmemory.ToolNameSearchAgenticMemory, Category: "agentic_memory", NewTool: bindMemory(agenticmemory.NewSearchAgenticMemory)},
		// observability: PPLQuery is POST-only but Python marks it
		// bypass_write_filter, so it survives the write filter.
		{Name: core.ToolNamePPLQuery, Category: "observability", WriteOnly: true, BypassWrite: true, NewTool: bindClient(core.NewPPLQuery)},
	}
}
