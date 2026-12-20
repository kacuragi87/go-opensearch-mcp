package tools

import (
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
	Name        string
	WriteOnly   bool
	BypassWrite bool
	NewTool     func() (mcp.Tool, mcpgo.ToolHandlerFunc)
}
