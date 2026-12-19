package agenticmemory

import (
	"context"
	"fmt"
	"strings"

	client "github.com/kacuragi87/go-opensearch-mcp/internal/opensearch_client"
	format "github.com/kacuragi87/go-opensearch-mcp/internal/tools/format"
	mcp "github.com/mark3labs/mcp-go/mcp"
)

const ToolNameUpdateAgenticMemory = "UpdateAgenticMemoryTool"

// The three field sets from UpdateAgenticMemoryArgs (params.py).
var (
	sessionOnlyFields  = []string{"summary", "agents", "additional_info"}
	workingOnlyFields  = []string{"messages", "structured_data", "binary_data"}
	longTermOnlyFields = []string{"memory"}

	updatableWorkingFields  = []string{"messages", "structured_data", "binary_data", "tags", "metadata"}
	updatableLongTermFields = []string{"memory", "tags", "metadata"}
)

// toolUpdateAgenticMemory builds the tool definition. The schema mirrors
// Python's UpdateAgenticMemoryArgs: type (required, three updatable values —
// history is rejected by the handler), id (required), then the per-type field
// sets; all optional individually. memory_container_id is optional (the
// injection contract).
func toolUpdateAgenticMemory() mcp.Tool {
	return mcp.NewTool(ToolNameUpdateAgenticMemory,
		mcp.WithDescription("Update a specific memory by its type and ID."),
		mcp.WithString("memory_container_id",
			mcp.Description("The ID of the memory container. When omitted, the configured default (tools.agentic_memory.memory_container_id / OPENSEARCH_MEMORY_CONTAINER_ID) is used."),
		),
		mcp.WithString("type",
			mcp.Description("The memory type. Valid values are sessions, working, and long-term. Note that history memory cannot be updated."),
			mcp.Required(),
			mcp.Enum("sessions", "working", "long-term"),
		),
		mcp.WithString("id",
			mcp.Description("The ID of the memory to update."),
			mcp.Required(),
		),
		mcp.WithString("summary",
			mcp.Description("The summary of the session."),
		),
		mcp.WithObject("metadata",
			mcp.Description("Additional metadata for the memory (for example, status, branch, or custom fields)."),
		),
		mcp.WithObject("agents",
			mcp.Description("Additional information about the agents."),
		),
		mcp.WithObject("additional_info",
			mcp.Description("Additional metadata to associate with the session."),
		),
		mcp.WithArray("messages",
			mcp.Description("Updated conversation messages (for conversation type)."),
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
			mcp.Description("Updated structured data content (for data memory payloads)."),
		),
		mcp.WithString("binary_data",
			mcp.Description("Updated binary data content encoded as a Base64 string (for data memory payloads)."),
		),
		mcp.WithObject("tags",
			mcp.Description("Updated tags for categorization."),
		),
		mcp.WithString("memory",
			mcp.Description("The updated memory content."),
		),
	)
}

// updateBodyFields is the full set of body fields — the union of the three
// per-type sets plus the shared metadata/tags. The handler validates
// exclusivity first, then the body carries only the fields the call set
// (Python sends only set fields; memory_container_id/type/id are routing
// fields and never ride the body).
var updateBodyFields = []string{
	"summary", "metadata", "agents", "additional_info",
	"messages", "structured_data", "binary_data", "tags", "memory",
}

// toolUpdateAgenticMemoryHandler ports Python's update_agentic_memory_tool:
// the version gate at 3.3.0, the container ID resolution, type validation
// (history rejected), the params.py field-exclusivity rules as bare tool
// errors naming the field and the violated rule, then PUT
// /memories/<type>/<id> and "Memory updated:" + the verbatim body.
func toolUpdateAgenticMemoryHandler(ctx context.Context, c *client.Client, cfg Config, tcr mcp.CallToolRequest) (*mcp.CallToolResult, error) {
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

	memoryType, err := rawFieldString(tcr, "type", "'type' field is required: valid values are 'sessions', 'working' or 'long-term'; history cannot be updated")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}
	if !validUpdateMemoryTypes[memoryType] {
		return mcp.NewToolResultError(fmt.Sprintf("type %q is not valid: valid values are 'sessions', 'working' or 'long-term'; history memory cannot be updated", memoryType)), nil
	}

	id, err := rawFieldString(tcr, "id", "'id' field is required: the ID of the memory to update")
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	if err := validateUpdateFields(tcr, memoryType); err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	body, err := memoryBody(tcr, updateBodyFields...)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	resp, err := c.UpdateAgenticMemoryRaw(ctx, containerID, memoryType, id, body)
	if err != nil {
		return mcp.NewToolResultError(format.ToolError("", err)), nil
	}

	return mcp.NewToolResultText("Memory updated:\n" + string(resp)), nil
}

// validateUpdateFields ports UpdateAgenticMemoryArgs.validate_memory_type_fields
// (params.py): fields exclusive to another memory type are bare errors naming
// the field; working and long-term updates need at least one updatable field.
func validateUpdateFields(tcr mcp.CallToolRequest, memoryType string) error {
	var disallowed []string
	switch memoryType {
	case "sessions":
		disallowed = append(append([]string{}, workingOnlyFields...), longTermOnlyFields...)
	case "working":
		disallowed = append(append([]string{}, sessionOnlyFields...), longTermOnlyFields...)
	case "long-term":
		disallowed = append(append([]string{}, sessionOnlyFields...), workingOnlyFields...)
	default:
		return nil // validated by the caller
	}

	for _, field := range disallowed {
		ok, err := rawFieldOK(tcr, field)
		if err != nil {
			return err
		}
		if ok {
			return fmt.Errorf("'%s' should not be provided when updating %s memory", field, memoryType)
		}
	}

	switch memoryType {
	case "working":
		ok, err := anyFieldPresent(tcr, updatableWorkingFields)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("At least one field (%s) must be provided for updating working memory", strings.Join(updatableWorkingFields, ", "))
		}
	case "long-term":
		ok, err := anyFieldPresent(tcr, updatableLongTermFields)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("At least one field (%s) must be provided for updating long-term memory", strings.Join(updatableLongTermFields, ", "))
		}
	}
	return nil
}

func anyFieldPresent(tcr mcp.CallToolRequest, fields []string) (bool, error) {
	for _, field := range fields {
		ok, err := rawFieldOK(tcr, field)
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}
