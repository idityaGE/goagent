package agent

import (
	"time"

	"github.com/idityage/goagent/core"
)

type EventType string

const (
	EventAgentStart         EventType = "agent_start"
	EventAgentEnd           EventType = "agent_end"
	EventTurnStart          EventType = "turn_start"
	EventTurnEnd            EventType = "turn_end"
	EventRetry              EventType = "retry"
	EventMessageStart       EventType = "message_start"
	EventMessageDelta       EventType = "message_delta"
	EventThinkingDelta      EventType = "thinking_delta"
	EventMessageEnd         EventType = "message_end"
	EventToolExecutionStart EventType = "tool_execution_start"
	EventToolExecutionEnd   EventType = "tool_execution_end"
	EventError              EventType = "error"
)

type Event struct {
	Type        EventType       `json:"type"`
	Turn        int             `json:"turn,omitempty"`
	MessageRole core.Role       `json:"message_role,omitempty"`
	Delta       string          `json:"delta,omitempty"`
	Message     core.Message    `json:"message"`
	ToolCall    core.ToolCall   `json:"tool_call"`
	Result      core.ToolResult `json:"result"`
	Attempt     int             `json:"attempt,omitempty"`
	MaxAttempts int             `json:"max_attempts,omitempty"`
	Delay       time.Duration   `json:"delay,omitempty"`
	Text        string          `json:"message_text,omitempty"`
	Recoverable bool            `json:"recoverable,omitempty"`
	Data        core.JSONObject `json:"data,omitempty"`
}

type EventSink func(Event) error
