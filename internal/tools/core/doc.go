// Package core is the core tool domain: PPLQuery (observability category,
// exempt from the write filter) and the GenericOpenSearchApi passthrough
// (core_tools), which carries the runtime write gate — with allow_write
// false it rejects POST/PUT/DELETE/PATCH at call time. Tools are exported as
// constructors returning (mcp.Tool, mcpgo.ToolHandlerFunc) for the central
// registry in internal/tools; this package never registers itself into the
// server.
package core
