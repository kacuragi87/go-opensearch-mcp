package cluster

import (
	"testing"

	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// TestClusterConstructors checks the exported constructors the central
// registry (internal/tools) consumes: each returns its tool definition under
// the ToolName constant and a non-nil handler. Nothing is registered on a
// server here — registration is the registry's job. The nil client is only
// captured by the constructor, never called.
func TestClusterConstructors(t *testing.T) {
	cases := []struct {
		wantName string
		newTool  func() (mcp.Tool, mcpgo.ToolHandlerFunc)
	}{
		{ToolNameGetClusterState, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewGetClusterState(nil) }},
		{ToolNameGetNodes, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewGetNodes(nil) }},
		{ToolNameCatNodes, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewCatNodes(nil) }},
		{ToolNameGetNodesHotThreads, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewGetNodesHotThreads(nil) }},
		{ToolNameGetLongRunningTasks, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewGetLongRunningTasks(nil) }},
		{ToolNameGetQueryInsights, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewGetQueryInsights(nil) }},
		{ToolNameListClusters, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewListClusters(nil) }},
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
