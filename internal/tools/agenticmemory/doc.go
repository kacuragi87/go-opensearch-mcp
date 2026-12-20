// Package agenticmemory is the agentic-memory tool domain: seven tools
// (create session, add, get, update, delete by id or query, search) in the
// agentic_memory category, gated on cluster version 3.3.0. Tools are
// exported as constructors returning (mcp.Tool, mcpgo.ToolHandlerFunc) for
// the central registry in internal/tools; this package never registers
// itself into the server.
package agenticmemory
