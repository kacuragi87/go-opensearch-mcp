// Package search is the Search Relevance Workbench domain: nineteen tools
// (query sets, search configurations, judgment lists, experiments) in the
// search_relevance category. Tools are exported as constructors returning
// (mcp.Tool, mcpgo.ToolHandlerFunc) for the central registry in
// internal/tools; this package never registers itself into the server.
package search
