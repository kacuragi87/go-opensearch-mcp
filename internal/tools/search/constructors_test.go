package search

import (
	"testing"

	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// TestSearchConstructors checks the exported constructors the central
// registry (internal/tools) consumes: each returns its tool definition under
// the ToolName constant and a non-nil handler. Nothing is registered on a
// server here — registration is the registry's job. The nil client is only
// captured by the constructor, never called.
func TestSearchConstructors(t *testing.T) {
	cases := []struct {
		wantName string
		newTool  func() (mcp.Tool, mcpgo.ToolHandlerFunc)
	}{
		{ToolNameGetQuerySet, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewGetQuerySet(nil) }},
		{ToolNameCreateQuerySet, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewCreateQuerySet(nil) }},
		{ToolNameSampleQuerySet, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewSampleQuerySet(nil) }},
		{ToolNameDeleteQuerySet, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewDeleteQuerySet(nil) }},
		{ToolNameGetExperiment, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewGetExperiment(nil) }},
		{ToolNameCreateExperiment, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewCreateExperiment(nil) }},
		{ToolNameDeleteExperiment, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewDeleteExperiment(nil) }},
		{ToolNameGetJudgmentList, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewGetJudgmentList(nil) }},
		{ToolNameCreateJudgmentList, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewCreateJudgmentList(nil) }},
		{ToolNameCreateUBIJudgmentList, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewCreateUBIJudgmentList(nil) }},
		{ToolNameCreateLLMJudgmentList, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewCreateLLMJudgmentList(nil) }},
		{ToolNameDeleteJudgmentList, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewDeleteJudgmentList(nil) }},
		{ToolNameCreateSearchConfiguration, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewCreateSearchConfiguration(nil) }},
		{ToolNameGetSearchConfiguration, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewGetSearchConfiguration(nil) }},
		{ToolNameDeleteSearchConfiguration, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewDeleteSearchConfiguration(nil) }},
		{ToolNameSearchQuerySets, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewSearchQuerySets(nil) }},
		{ToolNameSearchSearchConfigurations, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewSearchSearchConfigurations(nil) }},
		{ToolNameSearchJudgments, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewSearchJudgments(nil) }},
		{ToolNameSearchExperiments, func() (mcp.Tool, mcpgo.ToolHandlerFunc) { return NewSearchExperiments(nil) }},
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
