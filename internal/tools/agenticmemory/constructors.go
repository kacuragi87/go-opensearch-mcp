package agenticmemory

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	mcp "github.com/mark3labs/mcp-go/mcp"
	mcpgo "github.com/mark3labs/mcp-go/server"
)

// The NewXxx constructors expose each agentic-memory tool to the central
// registry (internal/tools), which builds ToolSpecs around them — the registry
// must not be imported from here (import cycle), so a constructor returns only
// (mcp.Tool, mcpgo.ToolHandlerFunc). Signatures are uniform — client plus the
// group config — matching Register; the read/write classification is registry
// ToolSpec metadata, not domain code.

// NewCreateAgenticMemorySession builds the CreateAgenticMemorySessionTool definition and handler.
func NewCreateAgenticMemorySession(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolCreateAgenticMemorySession()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolCreateAgenticMemorySessionHandler(ctx, c, cfg, tcr)
	}
}

// NewAddAgenticMemories builds the AddAgenticMemoriesTool definition and handler.
func NewAddAgenticMemories(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolAddAgenticMemories()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolAddAgenticMemoriesHandler(ctx, c, cfg, tcr)
	}
}

// NewGetAgenticMemory builds the GetAgenticMemoryTool definition and handler.
func NewGetAgenticMemory(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolGetAgenticMemory()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolGetAgenticMemoryHandler(ctx, c, cfg, tcr)
	}
}

// NewUpdateAgenticMemory builds the UpdateAgenticMemoryTool definition and handler.
func NewUpdateAgenticMemory(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolUpdateAgenticMemory()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolUpdateAgenticMemoryHandler(ctx, c, cfg, tcr)
	}
}

// NewDeleteAgenticMemoryByID builds the DeleteAgenticMemoryByIDTool definition and handler.
func NewDeleteAgenticMemoryByID(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolDeleteAgenticMemoryByID()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolDeleteAgenticMemoryByIDHandler(ctx, c, cfg, tcr)
	}
}

// NewDeleteAgenticMemoryByQuery builds the DeleteAgenticMemoryByQueryTool definition and handler.
func NewDeleteAgenticMemoryByQuery(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolDeleteAgenticMemoryByQuery()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolDeleteAgenticMemoryByQueryHandler(ctx, c, cfg, tcr)
	}
}

// NewSearchAgenticMemory builds the SearchAgenticMemoryTool definition and handler.
func NewSearchAgenticMemory(c *client.Client, cfg Config) (mcp.Tool, mcpgo.ToolHandlerFunc) {
	tool := toolSearchAgenticMemory()
	return tool, func(ctx context.Context, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return toolSearchAgenticMemoryHandler(ctx, c, cfg, tcr)
	}
}
