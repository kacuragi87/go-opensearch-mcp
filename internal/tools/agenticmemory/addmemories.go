package agenticmemory

import (
	"context"
	"encoding/json"
	"fmt"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameAddAgenticMemories = "AddAgenticMemoriesTool"

// toolAddAgenticMemories builds the tool definition. The schema mirrors Python's
// AddAgenticMemoriesArgs: payload_type (required conversational|data), content
// fields messages/structured_data/binary_data, and optional namespace,
// metadata, tags, infer.
func toolAddAgenticMemories() mcp.Tool {
	return mcp.NewTool(ToolNameAddAgenticMemories,
		mcp.WithDescription("Add an agentic memory to a memory container."),
		mcp.WithString("memory_container_id",
			mcp.Description("The ID of the memory container. When omitted, the configured default (tools.agentic_memory.memory_container_id / OPENSEARCH_MEMORY_CONTAINER_ID) is used."),
		),
		mcp.WithString("payload_type",
			mcp.Description("The type of payload. Valid values are conversational or data."),
			mcp.Required(),
			mcp.Enum("conversational", "data"),
		),
		mcp.WithArray("messages",
			mcp.Description("A list of messages for a conversational payload. Required when payload_type is 'conversational'."),
			mcp.Items(map[string]any{
				"type": "object",
				"properties": map[string]any{
					"role": map[string]any{
						"type":        "string",
						"description": "The role of the entity (e.g., 'user', 'assistant').",
					},
					"content": map[string]any{
						"type":        "array",
						"description": "A list of content items for this message.",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"text": map[string]any{
									"type":        "string",
									"description": "The text content of the message.",
								},
								"type": map[string]any{
									"type":        "string",
									"description": "The type of the content (e.g., 'text').",
								},
							},
						},
					},
				},
			}),
		),
		mcp.WithObject("structured_data",
			mcp.Description("Structured data content for data memory. Required when payload_type is 'data'."),
		),
		mcp.WithString("binary_data",
			mcp.Description("Binary data content encoded as a Base64 string for binary payloads."),
		),
		mcp.WithObject("namespace",
			mcp.Description("The namespace context for organizing memories."),
		),
		mcp.WithObject("metadata",
			mcp.Description("Additional metadata for the memory."),
		),
		mcp.WithObject("tags",
			mcp.Description("Tags for categorizing and organizing memories."),
		),
		mcp.WithBoolean("infer",
			mcp.Description("Whether to use a large language model (LLM) to extract key information."),
			mcp.DefaultBool(false),
		),
	)
}

// toolAddAgenticMemoriesHandler ports Python's add_agentic_memories_tool. The
// validation rules come from AddAgenticMemoriesArgs.validate_payload_requirements
// (params.py), as bare tool errors naming the violated rule. payload_type's two
// values already force at least one content field (messages for
// conversational, structured_data for data), so params.py's "at least one
// content field" check is dead for a valid payload_type — as it is in Python.
func toolAddAgenticMemoriesHandler(ctx context.Context, c *client.Client, cfg Config, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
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

	payloadType, ok, err := rawField(tcr, "payload_type")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	if !ok {
		return mcp.NewToolResultError("'payload_type' field is required: valid values are 'conversational' or 'data'"), nil
	}
	var pt string
	if err := json.Unmarshal(payloadType, &pt); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	switch pt {
	case "conversational", "data":
	default:
		return mcp.NewToolResultError(fmt.Sprintf("payload_type %q is not valid: valid values are 'conversational' or 'data'", pt)), nil
	}

	messagesOK, err := rawFieldOK(tcr, "messages")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	structuredDataOK, err := rawFieldOK(tcr, "structured_data")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	switch pt {
	case "conversational":
		if !messagesOK {
			return mcp.NewToolResultError("'messages' field is required when payload_type is 'conversational'"), nil
		}
		if structuredDataOK {
			return mcp.NewToolResultError("'structured_data' should not be provided when payload_type is 'conversational'"), nil
		}
	case "data":
		if !structuredDataOK {
			return mcp.NewToolResultError("'structured_data' field is required when payload_type is 'data'"), nil
		}
		if messagesOK {
			return mcp.NewToolResultError("'messages' should not be provided when payload_type is 'data'"), nil
		}
	}
	body, err := memoryBody(tcr, "payload_type", "messages", "structured_data", "binary_data", "namespace", "metadata", "tags", "infer")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	// infer always rides the body: Python's model_dump(exclude_none=True) emits
	// the field's default (infer=False) even when the call omits it — it is the
	// LLM-strategy switch, not a cosmetics field.
	if _, ok, err := rawField(tcr, "infer"); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	} else if !ok {
		// memoryBody closes with '}' and the body always carries payload_type
		// (required above), so dropping the final byte and re-appending is safe.
		body = append(body[:len(body)-1], []byte(`,"infer":false}`)...)
	}

	resp, err := c.AddAgenticMemoriesRaw(ctx, containerID, body)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	return mcp.NewToolResultText("Memories added:\n" + string(resp)), nil
}
