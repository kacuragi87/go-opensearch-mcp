package agenticmemory

import (
	"context"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameCreateAgenticMemorySession = "CreateAgenticMemorySessionTool"

// toolCreateAgenticMemorySession builds the tool definition. The schema mirrors
// Python's CreateAgenticMemorySessionArgs: session_id, summary (strings),
// metadata, namespace (objects) — all optional. memory_container_id is optional
// here because the injection contract lets config/env fill it.
func toolCreateAgenticMemorySession() mcp.Tool {
	return mcp.NewTool(ToolNameCreateAgenticMemorySession,
		mcp.WithDescription("Create a new session in a memory container."),
		mcp.WithString("memory_container_id",
			mcp.Description("The ID of the memory container. When omitted, the configured default (tools.agentic_memory.memory_container_id / OPENSEARCH_MEMORY_CONTAINER_ID) is used."),
		),
		mcp.WithString("session_id",
			mcp.Description("A custom session ID. If provided, this ID is used for the session. If not provided, a random ID is generated."),
		),
		mcp.WithString("summary",
			mcp.Description("A session summary or description."),
		),
		mcp.WithObject("metadata",
			mcp.Description("Additional metadata for the session provided as key-value pairs."),
		),
		mcp.WithObject("namespace",
			mcp.Description("Namespace information for organizing the session."),
		),
	)
}

// toolCreateAgenticMemorySessionHandler ports Python's
// create_agentic_memory_session_tool: the version gate at 3.3.0, the container
// ID resolution, then a body assembled from exactly the fields the call set
// (Python sends only set fields) — rawField keeps each field's literal bytes.
func toolCreateAgenticMemorySessionHandler(ctx context.Context, c *client.Client, cfg Config, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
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

	body, err := memoryBody(tcr, "session_id", "summary", "metadata", "namespace")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	resp, err := c.CreateAgenticMemorySessionRaw(ctx, containerID, body)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	// Raw bytes are the cluster's reply verbatim; Python's json.dumps
	// separators=(',', ':') matches the compact wire JSON the fake cluster
	// records.
	return mcp.NewToolResultText("Session created:\n" + string(resp)), nil
}
