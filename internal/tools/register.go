package tools

import (
	"github.com/kacuragi87/go-opensearch-mcp/internal/client"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/indices"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// Register wires every domain's tools into the server. It is the single call
// site mcpserver.New uses, so a future tool-visibility policy has one obvious
// home and the tool list is one list to reason about. cfg carries the
// tool-visibility policy (overrides, per-tool limits) that the aggregator
// reads and threads down to each domain as the values its tools need; the
// chain is tool → aggregator → cfg, and domains never import the aggregator.
func Register(s *mcpgo.MCPServer, c *client.Client, cfg Config) {
	maxSizeLimit := 100
	if o, ok := cfg.Overrides["SearchIndexTool"]; ok && o.MaxSizeLimit != nil {
		maxSizeLimit = *o.MaxSizeLimit
	}
	indices.Register(s, c, indices.Options{MaxSizeLimit: maxSizeLimit})
}