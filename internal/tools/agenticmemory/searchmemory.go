package agenticmemory

import (
	"context"
	"errors"
	"fmt"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameSearchAgenticMemory = "SearchAgenticMemoryTool"

// toolSearchAgenticMemory builds the tool definition. The schema mirrors
// Python's SearchAgenticMemoryArgs: type (required, all four values), query
// (required, OpenSearch query DSL object) and sort (optional array);
// memory_container_id is optional (the injection contract).
func toolSearchAgenticMemory() mcp.Tool {
	return mcp.NewTool(ToolNameSearchAgenticMemory,
		mcp.WithDescription("Search for agentic memories using an OpenSearch query DSL."),
		mcp.WithString("memory_container_id",
			mcp.Description("The ID of the memory container. When omitted, the configured default (tools.agentic_memory.memory_container_id / OPENSEARCH_MEMORY_CONTAINER_ID) is used."),
		),
		mcp.WithString("type",
			mcp.Description("The memory type. Valid values are sessions, working, long-term, and history."),
			mcp.Required(),
			mcp.Enum("sessions", "working", "long-term", "history"),
		),
		mcp.WithObject("query",
			mcp.Description("The search query using OpenSearch query DSL."),
			mcp.Required(),
		),
		mcp.WithArray("sort",
			mcp.Description("Sort specification for the search results, e.g. [{\"created_time\": {\"order\": \"desc\"}}]."),
			// The item schema advertises the object form only; the OpenSearch
			// short form {"created_time": "desc"} passes the handler untouched
			// but is not expressible in a clean anyOf via mcp.Items.
			mcp.Items(map[string]any{
				"type":        "object",
				"description": "One sort clause: a field name mapped to its order object, e.g. {\"created_time\": {\"order\": \"desc\"}}.",
				"additionalProperties": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"order": map[string]any{
							"type":        "string",
							"description": "The sort order (e.g., 'asc' or 'desc').",
						},
					},
				},
			}),
		),
	)
}

// toolSearchAgenticMemoryHandler ports Python's search_agentic_memory_tool:
// the version gate at 3.3.0, the container ID resolution, type validation and
// required query, then GET /memories/<type>/_search with {"query": <query>} +
// "sort" when present (raw bytes for both) and "Search results (<type>):" +
// the verbatim body.
func toolSearchAgenticMemoryHandler(ctx context.Context, c *client.Client, cfg Config, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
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

	// The body is {"query": <query>[, "sort": <sort>]} — memoryBody assembles
	// it from raw envelope bytes (big integers keep their literal form), and
	// memory_container_id/type never ride the body.
	if ok, err := rawFieldOK(tcr, "query"); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	} else if !ok {
		return mcp.NewToolResultError(format.ToolError("", errors.New("'query' field is required: the search query using OpenSearch query DSL"))), nil
	}
	body, err := memoryBody(tcr, "query", "sort")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	resp, err := c.SearchAgenticMemoryRaw(ctx, containerID, memoryType, body)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	return mcp.NewToolResultText(fmt.Sprintf("Search results (%s):\n", memoryType) + string(resp)), nil
}
