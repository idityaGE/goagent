package provider

import (
	"time"

	"github.com/idityage/goagent/core"
)

type EventType string

const (
	EventResponseStart EventType = "response_start"
	EventRetry         EventType = "retry"
	EventTextDelta     EventType = "text_delta"
	EventThinkingDelta EventType = "thinking_delta"
	EventToolCall      EventType = "tool_call"
	EventResponseEnd   EventType = "response_end"
	EventError         EventType = "error"
)

type Event struct {
	Type         EventType       `json:"type"`
	Model        string          `json:"model,omitempty"`
	Attempt      int             `json:"attempt,omitempty"`
	MaxAttempts  int             `json:"max_attempts,omitempty"`
	Delay        time.Duration   `json:"delay,omitempty"`
	Message      string          `json:"message,omitempty"`
	Data         core.JSONObject `json:"data,omitempty"`
	Delta        string          `json:"delta,omitempty"`
	ToolCall     core.ToolCall   `json:"tool_call"`
	Assistant    core.Message    `json:"assistant"`
	FinishReason string          `json:"finish_reason,omitempty"`
}

type EventSink func(Event) error

func ResponseStart(model string) Event {
	return Event{Type: EventResponseStart, Model: model}
}

func TextDelta(delta string) Event {
	return Event{Type: EventTextDelta, Delta: delta}
}

func ThinkingDelta(delta string) Event {
	return Event{Type: EventThinkingDelta, Delta: delta}
}

func ToolCall(call core.ToolCall) Event {
	return Event{Type: EventToolCall, ToolCall: call}
}

func ResponseEnd(message core.Message, finishReason string) Event {
	return Event{Type: EventResponseEnd, Assistant: message, FinishReason: finishReason}
}

func Error(message string, data core.JSONObject) Event {
	return Event{Type: EventError, Message: message, Data: data}
}
