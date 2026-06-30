package core

type ToolCall struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Arguments JSONObject `json:"arguments,omitempty"`
}

type ToolResult struct {
	ToolCallID string     `json:"tool_call_id"`
	Name       string     `json:"name"`
	OK         bool       `json:"ok"`
	Content    string     `json:"content"`
	Data       JSONObject `json:"data,omitempty"`
	Details    JSONObject `json:"details,omitempty"`
	Error      string     `json:"error,omitempty"`
}

type ToolSpec struct {
	Name             string     `json:"name"`
	Description      string     `json:"description"`
	InputSchema      JSONObject `json:"input_schema"`
	PromptSnippet    string     `json:"prompt_snippet,omitempty"`
	PromptGuidelines []string   `json:"prompt_guidelines,omitempty"`
}

func cloneToolCalls(calls []ToolCall) []ToolCall {
	if calls == nil {
		return nil
	}
	out := make([]ToolCall, len(calls))
	for i := range calls {
		out[i] = calls[i]
		out[i].Arguments = cloneObject(calls[i].Arguments)
	}
	return out
}
