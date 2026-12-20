package tools

import (
	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// ToolSpec is a tool declaration for the central registry. It lives in the
// aggregator package: domains must not import this package (import cycle), so
// domains export constructors returning (mcp.Tool, mcpgo.ToolHandlerFunc) and
// the aggregator wraps them here with name/write metadata. The category is
// not carried here — CategoryStamp resolves it from the category maps at
// stamp time.
type ToolSpec struct {
	Name string
	// MinVersion is the lowest cluster version the tool supports; the zero
	// Version means no gate. It mirrors the handler's per-call CheckVersion
	// literal and Python's TOOL_REGISTRY min_version, so the registration
	// gate can drop a tool that could never run instead of failing every
	// call at runtime.
	MinVersion  client.Version
	WriteOnly   bool
	BypassWrite bool
	NewTool     func() (mcp.Tool, mcpgo.ToolHandlerFunc)
}
