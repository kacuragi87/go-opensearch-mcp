package tools

import (
	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// ToolSpec is a tool declaration for the central registry. It lives in the
// aggregator package: domains must not import this package (import cycle), so
// domains export constructors returning (mcp.Tool, mcpgo.ToolHandlerFunc) and
// the aggregator wraps them here with name/category/write metadata.
type ToolSpec struct {
	Name        string
	Category    string
	WriteOnly   bool
	BypassWrite bool
	NewTool     func() (mcp.Tool, mcpgo.ToolHandlerFunc)
}
