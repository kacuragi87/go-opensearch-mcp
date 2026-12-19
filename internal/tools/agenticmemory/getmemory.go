package agenticmemory

import (
	"context"
	"fmt"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameGetAgenticMemory = "GetAgenticMemoryTool"

// toolGetAgenticMemory builds the tool definition. The schema mirrors Python's
// GetAgenticMemoryArgs: type (required, all four values), id (required) and
// memory_container_id (optional — the injection contract lets config/env fill
// it).
func toolGetAgenticMemory() mcp.Tool {
	return mcp.NewTool(ToolNameGetAgenticMemory,
		mcp.WithDescription("Retrieve a specific memory by its type and ID."),
		mcp.WithString("memory_container_id",
			mcp.Description("The ID of the memory container. When omitted, the configured default (tools.agentic_memory.memory_container_id / OPENSEARCH_MEMORY_CONTAINER_ID) is used."),
		),
		mcp.WithString("type",
			mcp.Description("The memory type. Valid values are sessions, working, long-term, and history."),
			mcp.Required(),
			mcp.Enum("sessions", "working", "long-term", "history"),
		),
		mcp.WithString("id",
			mcp.Description("The ID of the memory to retrieve."),
			mcp.Required(),
		),
	)
}

// toolGetAgenticMemoryHandler ports Python's get_agentic_memory_tool: the
// version gate at 3.3.0, the container ID resolution, type/id validation
// (mcp.Required() is advisory — the handler enforces it like pydantic does),
// then GET /memories/<type>/<id> and "Memory <id> (<type>):" + the verbatim
// body.
func toolGetAgenticMemoryHandler(ctx context.Context, c *client.Client, cfg Config, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if c == nil {
		return mcp.NewToolResultError("no cluster client"), nil
	}

	if err := c.CheckVersion(ctx, client.Version{Major: 3, Minor: 3, Patch: 0}); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	containerID, err := resolveContainerID(tcr, cfg)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	memoryType, err := rawFieldString(tcr, "type", "'type' field is required: valid values are 'sessions', 'working', 'long-term' or 'history'")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	if !validMemoryTypes[memoryType] {
		return mcp.NewToolResultError(fmt.Sprintf("type %q is not valid: valid values are 'sessions', 'working', 'long-term' or 'history'", memoryType)), nil
	}

	id, err := rawFieldString(tcr, "id", "'id' field is required: the ID of the memory")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	resp, err := c.GetAgenticMemoryRaw(ctx, containerID, memoryType, id)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	return mcp.NewToolResultText(fmt.Sprintf("Memory %s (%s):\n", id, memoryType) + string(resp)), nil
}
