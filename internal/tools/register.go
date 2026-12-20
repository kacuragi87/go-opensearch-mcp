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
// tool's _meta via CategoryStamp (last-wins across BuiltinCategoryTools and
// user categories) before the server takes it. This is the single call site
// mcpserver.New uses, so the tool list and the filtering policy have one home.
// onWriteBlocked is the metric callback GenericApi's runtime write gate
// invokes; nil is safe — counting the block is the caller's choice. cfg
// carries the policy and each domain's typed configuration block.
func Register(s *mcpgo.MCPServer, c *client.Client, cfg Config, onWriteBlocked func(string)) {
	for _, spec := range ApplyFilters(buildRegistry(c, cfg, onWriteBlocked), cfg) {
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
		// core_tools — indices domain: eight reads.
		{Name: indices.ToolNameListIndex, NewTool: bindIndices(indices.NewListIndex)},
		{Name: indices.ToolNameIndexMapping, NewTool: bindIndices(indices.NewIndexMapping)},
		{Name: indices.ToolNameSearchIndex, NewTool: bindIndices(indices.NewSearchIndex)},
		{Name: indices.ToolNameGetShards, NewTool: bindIndices(indices.NewGetShards)},
		{Name: indices.ToolNameGetIndexInfo, NewTool: bindIndices(indices.NewGetIndexInfo)},
		{Name: indices.ToolNameGetIndexStats, NewTool: bindIndices(indices.NewGetIndexStats)},
		{Name: indices.ToolNameGetSegments, NewTool: bindIndices(indices.NewGetSegments)},
		{Name: indices.ToolNameGetAllocation, NewTool: bindIndices(indices.NewGetAllocation)},
		// core_tools — cluster domain: seven reads.
		{Name: cluster.ToolNameGetClusterState, NewTool: bindClient(cluster.NewGetClusterState)},
		{Name: cluster.ToolNameGetNodes, NewTool: bindClient(cluster.NewGetNodes)},
		{Name: cluster.ToolNameCatNodes, NewTool: bindClient(cluster.NewCatNodes)},
		{Name: cluster.ToolNameGetNodesHotThreads, NewTool: bindClient(cluster.NewGetNodesHotThreads)},
		{Name: cluster.ToolNameGetLongRunningTasks, NewTool: bindClient(cluster.NewGetLongRunningTasks)},
		{Name: cluster.ToolNameGetQueryInsights, NewTool: bindClient(cluster.NewGetQueryInsights)},
		{Name: cluster.ToolNameListClusters, NewTool: bindClient(cluster.NewListClusters)},
		// core_tools — the generic API passthrough is a read in the registry;
		// its write gate is runtime (allowWrite + the blocked-write callback).
		{Name: core.ToolNameGenericOpenSearchAPI, NewTool: func() (mcp.Tool, mcpgo.ToolHandlerFunc) {
			return core.NewGenericOpenSearchAPI(c, cfg.AllowWrite, onWriteBlocked)
		}},
		// search_relevance: 8 reads, 11 write-only.
		{Name: search.ToolNameGetQuerySet, NewTool: bindClient(search.NewGetQuerySet)},
		{Name: search.ToolNameCreateQuerySet, WriteOnly: true, NewTool: bindClient(search.NewCreateQuerySet)},
		{Name: search.ToolNameSampleQuerySet, WriteOnly: true, NewTool: bindClient(search.NewSampleQuerySet)},
		{Name: search.ToolNameDeleteQuerySet, WriteOnly: true, NewTool: bindClient(search.NewDeleteQuerySet)},
		{Name: search.ToolNameGetExperiment, NewTool: bindClient(search.NewGetExperiment)},
		{Name: search.ToolNameCreateExperiment, WriteOnly: true, NewTool: bindClient(search.NewCreateExperiment)},
		{Name: search.ToolNameDeleteExperiment, WriteOnly: true, NewTool: bindClient(search.NewDeleteExperiment)},
		{Name: search.ToolNameGetJudgmentList, NewTool: bindClient(search.NewGetJudgmentList)},
		{Name: search.ToolNameCreateJudgmentList, WriteOnly: true, NewTool: bindClient(search.NewCreateJudgmentList)},
		{Name: search.ToolNameCreateUBIJudgmentList, WriteOnly: true, NewTool: bindClient(search.NewCreateUBIJudgmentList)},
		{Name: search.ToolNameCreateLLMJudgmentList, WriteOnly: true, NewTool: bindClient(search.NewCreateLLMJudgmentList)},
		{Name: search.ToolNameDeleteJudgmentList, WriteOnly: true, NewTool: bindClient(search.NewDeleteJudgmentList)},
		{Name: search.ToolNameCreateSearchConfiguration, WriteOnly: true, NewTool: bindClient(search.NewCreateSearchConfiguration)},
		{Name: search.ToolNameGetSearchConfiguration, NewTool: bindClient(search.NewGetSearchConfiguration)},
		{Name: search.ToolNameDeleteSearchConfiguration, WriteOnly: true, NewTool: bindClient(search.NewDeleteSearchConfiguration)},
		{Name: search.ToolNameSearchQuerySets, NewTool: bindClient(search.NewSearchQuerySets)},
		{Name: search.ToolNameSearchSearchConfigurations, NewTool: bindClient(search.NewSearchSearchConfigurations)},
		{Name: search.ToolNameSearchJudgments, NewTool: bindClient(search.NewSearchJudgments)},
		{Name: search.ToolNameSearchExperiments, NewTool: bindClient(search.NewSearchExperiments)},
		// agentic_memory: 2 reads, 5 write-only.
		{Name: agenticmemory.ToolNameCreateAgenticMemorySession, WriteOnly: true, NewTool: bindMemory(agenticmemory.NewCreateAgenticMemorySession)},
		{Name: agenticmemory.ToolNameAddAgenticMemories, WriteOnly: true, NewTool: bindMemory(agenticmemory.NewAddAgenticMemories)},
		{Name: agenticmemory.ToolNameGetAgenticMemory, NewTool: bindMemory(agenticmemory.NewGetAgenticMemory)},
		{Name: agenticmemory.ToolNameUpdateAgenticMemory, WriteOnly: true, NewTool: bindMemory(agenticmemory.NewUpdateAgenticMemory)},
		{Name: agenticmemory.ToolNameDeleteAgenticMemoryByID, WriteOnly: true, NewTool: bindMemory(agenticmemory.NewDeleteAgenticMemoryByID)},
		{Name: agenticmemory.ToolNameDeleteAgenticMemoryByQuery, WriteOnly: true, NewTool: bindMemory(agenticmemory.NewDeleteAgenticMemoryByQuery)},
		{Name: agenticmemory.ToolNameSearchAgenticMemory, NewTool: bindMemory(agenticmemory.NewSearchAgenticMemory)},
		// observability: PPLQuery is POST-only but Python marks it
		// bypass_write_filter, so it survives the write filter.
		{Name: core.ToolNamePPLQuery, WriteOnly: true, BypassWrite: true, NewTool: bindClient(core.NewPPLQuery)},
	}
}
