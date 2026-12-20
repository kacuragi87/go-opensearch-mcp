package agenticmemory

import (
	"testing"

	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// TestAgenticMemoryConstructors checks the exported constructors the central
// registry (internal/tools) consumes: each returns its tool definition under
// the ToolName constant and a non-nil handler. Nothing is registered on a
// server here — registration is the registry's job. The nil client is only
// captured by the constructor, never called.
func TestAgenticMemoryConstructors(t *testing.T) {
	cases := []struct {
		wantName string
		newTool  func() (mcp.Tool, mcpgo.ToolHandlerFunc)
	}{
		{ToolNameCreateAgenticMemorySession, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewCreateAgenticMemorySession(nil, Config{}) }},
		{ToolNameAddAgenticMemories, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewAddAgenticMemories(nil, Config{}) }},
		{ToolNameGetAgenticMemory, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewGetAgenticMemory(nil, Config{}) }},
		{ToolNameUpdateAgenticMemory, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewUpdateAgenticMemory(nil, Config{}) }},
		{ToolNameDeleteAgenticMemoryByID, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewDeleteAgenticMemoryByID(nil, Config{}) }},
		{ToolNameDeleteAgenticMemoryByQuery, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewDeleteAgenticMemoryByQuery(nil, Config{}) }},
		{ToolNameSearchAgenticMemory, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewSearchAgenticMemory(nil, Config{}) }},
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
