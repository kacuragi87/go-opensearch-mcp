package tools

import (
	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/agenticmemory"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/cluster"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/core"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/indices"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/search"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// Register wires every domain's tools into the server. It is the single call
// site mcpserver.New uses, so a future tool-visibility policy has one obvious
// home and the tool list is one list to reason about. cfg carries the
// tool-visibility policy and each domain's typed configuration block; the
// chain is tool → aggregator → cfg, and the aggregator hands each domain its
// own block.
func Register(s *mcpgo.MCPServer, c *client.Client, cfg Config) {
	indices.Register(s, c, cfg.Indices)
	cluster.Register(s, c)
	search.Register(s, c)
	core.Register(s, c)
	agenticmemory.Register(s, c, cfg.AgenticMemory)
}
