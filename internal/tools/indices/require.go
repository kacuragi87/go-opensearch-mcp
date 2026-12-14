package indices

import (
	mcp "github.com/mark3labs/mcp-go/mcp"
)

// requireIndex reads the required "index" argument, returning a tool error when
// it is missing or not a string. mcp.Required() in the schema is advisory — the
// server does not enforce it — so the handler must reject the call itself, as
// Python's pydantic validation does.
func requireIndex(tcr mcp.CallToolRequest) (string, *mcp.CallToolResult) {
	index, err := tcr.RequireString("index")
	if err != nil {
		return "", mcp.NewToolResultError(err.Error())
	}
	return index, nil
}
