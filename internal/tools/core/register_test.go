package core

import (
	"testing"

	mcpgo "github.com/mark3labs/mcp-go/server"
)

// TestCoreRegister asserts that Register adds both core tools to the server.
func TestCoreRegister(t *testing.T) {
	fc := startCluster(t, "", map[string]string{})
	c := fc.client(t)

	s := mcpgo.NewMCPServer("test", "dev")
	Register(s, c)

	tools := s.ListTools()
	if len(tools) != 2 {
		t.Errorf("registered %d tools; want 2", len(tools))
	}
	for _, name := range []string{ToolNamePPLQuery, ToolNameGenericOpenSearchAPI} {
		if _, ok := tools[name]; !ok {
			t.Errorf("tool %s not registered", name)
		}
	}
}
