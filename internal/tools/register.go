package tools

import (
	"github.com/kacuragi87/go-opensearch-mcp/internal/client"
	"github.com/kacuragi87/go-opensearch-mcp/internal/tools/indices"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// Register wires every domain's tools into the server. It is the single call
// site mcpserver.New uses, so a future tool-visibility policy has one obvious
// home and the tool list is one list to reason about.
func Register(s *mcpgo.MCPServer, c *client.Client) {
	indices.Register(s, c)
}
