package indices

import (
	"testing"

	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// TestIndicesConstructors checks the exported constructors the central
// registry (internal/tools) consumes: each returns its tool definition under
// the ToolName constant and a non-nil handler. Nothing is registered on a
// server here — registration is the registry's job. The nil client is only
// captured by the constructor, never called.
func TestIndicesConstructors(t *testing.T) {
	cases := []struct {
		wantName string
		newTool  func() (mcp.Tool, mcpgo.ToolHandlerFunc)
	}{
		{ToolNameListIndex, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewListIndex(nil, Config{}) }},
		{ToolNameIndexMapping, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewIndexMapping(nil, Config{}) }},
		{ToolNameSearchIndex, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewSearchIndex(nil, Config{}) }},
		{ToolNameGetShards, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewGetShards(nil, Config{}) }},
		{ToolNameGetIndexInfo, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewGetIndexInfo(nil, Config{}) }},
		{ToolNameGetIndexStats, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewGetIndexStats(nil, Config{}) }},
		{ToolNameGetSegments, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewGetSegments(nil, Config{}) }},
		{ToolNameGetAllocation, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewGetAllocation(nil, Config{}) }},
	}
	for _, tc := range cases {
		t.Run(tc.wantName, func(t *testing.T) {
			tool, handler := tc.newTool()
			if tool.Name != tc.wantName {
				t.Errorf("tool.Name = %q; want %q", tool.Name, tc.wantName)
			}
			if handler == nil {
				t.Error("handler = nil; want a ToolHandlerFunc")
			}
		})
	}
}
