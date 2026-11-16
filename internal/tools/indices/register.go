// Package indices holds the index-domain tools: list, mapping, info, stats,
// shards. The package exposes a single entry point, Register, and nothing
// else: the server assembles tools by calling one Register per domain, the
// way the spec's package split pins it.
//
// Dependencies point downward: indices → config, opensearch. mcp-go is the
// library every domain shares, like the toolkit it will become once the
// second tool needs shared formatting helpers.
package indices

import (
	"github.com/kacuragi87/go-opensearch-mcp/internal/opensearch"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// Deps is what the domain's handlers read from the program.
type Deps struct {
	Client *opensearch.Client
}

// Register adds every indices tool to the server. Tools are registered at
// construction, never at runtime, so listChanged stays false and a client
// that lists once at startup sees the full set.
func Register(s *mcpgo.MCPServer, deps Deps) {
	registerToolListIndex(s, deps)
}
