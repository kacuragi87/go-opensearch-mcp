package agenticmemory

import (
	"context"
	"errors"
	"fmt"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameDeleteAgenticMemoryByQuery = "DeleteAgenticMemoryByQueryTool"

// toolDeleteAgenticMemoryByQuery builds the tool definition. The schema mirrors
// Python's DeleteAgenticMemoryByQueryArgs: type (required, all four values),
// query (required, OpenSearch query DSL object); memory_container_id is
// optional (the injection contract).
func toolDeleteAgenticMemoryByQuery() mcp.Tool {
	return mcp.NewTool(ToolNameDeleteAgenticMemoryByQuery,
		mcp.WithDescription("Delete agentic memories matching an OpenSearch query DSL."),
		mcp.WithString("memory_container_id",
			mcp.Description("The ID of the memory container. When omitted, the configured default (tools.agentic_memory.memory_container_id / OPENSEARCH_MEMORY_CONTAINER_ID) is used."),
		),
		mcp.WithString("type",
			mcp.Description("The type of memory to delete. Valid values are sessions, working, long-term, and history."),
			mcp.Required(),
			mcp.Enum("sessions", "working", "long-term", "history"),
		),
		mcp.WithObject("query",
			mcp.Description("The query to match the memories you want to delete. This should be a valid OpenSearch query DSL object."),
			mcp.Required(),
		),
	)
}

// toolDeleteAgenticMemoryByQueryHandler ports Python's
// delete_agentic_memory_by_query_tool: the version gate at 3.3.0, the
// container ID resolution, type validation and required query, then POST
// /memories/<type>/_delete_by_query with {"query": <query>} (raw bytes, so big
// integers keep their literal form) and "Memories deleted by query:" + the
// verbatim body.
func toolDeleteAgenticMemoryByQueryHandler(ctx context.Context, c *client.Client, cfg Config, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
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

	// The body is {"query": <query>} only; memoryBody assembles it from raw
	// envelope bytes (big integers keep their literal form) and
	// memory_container_id/type never leak in.
	if ok, err := rawFieldOK(tcr, "query"); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	} else if !ok {
		return mcp.NewToolResultError(format.ToolError("", errors.New("'query' field is required: the query to match the memories you want to delete"))), nil
	}
	body, err := memoryBody(tcr, "query")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	resp, err := c.DeleteAgenticMemoryByQueryRaw(ctx, containerID, memoryType, body)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	return mcp.NewToolResultText("Memories deleted by query:\n" + string(resp)), nil
}
