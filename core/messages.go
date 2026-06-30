package core

type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// Message is a provider-neutral transcript entry. Role-specific constructors
// keep call sites clear without forcing every layer to switch on concrete types.
type Message struct {
	Role       Role       `json:"role"`
	Content    string     `json:"content,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"`
	OK         bool       `json:"ok,omitempty"`
	Data       JSONObject `json:"data,omitempty"`
	Details    JSONObject `json:"details,omitempty"`
	Error      string     `json:"error,omitempty"`
}

func NewUserMessage(content string) Message {
	return Message{Role: RoleUser, Content: content}
}

func NewAssistantMessage(content string, toolCalls []ToolCall) Message {
	return Message{Role: RoleAssistant, Content: content, ToolCalls: cloneToolCalls(toolCalls)}
}

func NewToolResultMessage(result ToolResult) Message {
	content := result.Content
	if !result.OK && result.Error != "" && content != "" && !contains(content, result.Error) {
		content += "\n\nError: " + result.Error
	}
	if content == "" && result.Data != nil {
		content = stringifyJSON(result.Data)
	}
	return Message{
		Role:       RoleTool,
		ToolCallID: result.ToolCallID,
		Name:       result.Name,
		Content:    content,
		OK:         result.OK,
		Data:       cloneObject(result.Data),
		Details:    cloneObject(result.Details),
		Error:      result.Error,
	}
}

func cloneMessages(messages []Message) []Message {
	if messages == nil {
		return nil
	}
	out := make([]Message, len(messages))
	for i := range messages {
		out[i] = messages[i]
		out[i].ToolCalls = cloneToolCalls(messages[i].ToolCalls)
		out[i].Data = cloneObject(messages[i].Data)
		out[i].Details = cloneObject(messages[i].Details)
	}
	return out
}
