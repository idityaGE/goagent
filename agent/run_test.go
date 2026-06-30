package agent

import (
	"context"
	"testing"
	"time"

	"github.com/idityage/goagent/core"
	"github.com/idityage/goagent/provider"
	"github.com/idityage/goagent/providers/fake"
)

func TestRunTextOnly(t *testing.T) {
	assistant := core.NewAssistantMessage("hello", nil)
	prov := fake.New([]provider.Event{
		provider.ResponseStart("test-model"),
		provider.TextDelta("hel"),
		provider.TextDelta("lo"),
		provider.ResponseEnd(assistant, "stop"),
	})
	var transcript []core.Message
	var events []EventType
	err := Run(context.Background(), RunConfig{Provider: prov, Model: "test-model"}, &transcript, func(event Event) error {
		events = append(events, event.Type)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(transcript) != 1 || transcript[0].Content != "hello" {
		t.Fatalf("unexpected transcript: %#v", transcript)
	}
	want := []EventType{EventAgentStart, EventTurnStart, EventMessageStart, EventMessageDelta, EventMessageDelta, EventMessageEnd, EventTurnEnd, EventAgentEnd}
	if !sameEvents(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
}

func TestRunToolCallContinuesWithOrderedResults(t *testing.T) {
	calls := []core.ToolCall{
		{ID: "slow", Name: "slow"},
		{ID: "fast", Name: "fast"},
	}
	prov := fake.New(
		[]provider.Event{
			provider.ResponseStart("test-model"),
			provider.ResponseEnd(core.NewAssistantMessage("tools", calls), "tool_calls"),
		},
		[]provider.Event{
			provider.ResponseStart("test-model"),
			provider.ResponseEnd(core.NewAssistantMessage("done", nil), "stop"),
		},
	)
	tools := []Tool{
		{
			Spec: core.ToolSpec{Name: "slow"},
			Executor: func(ctx context.Context, call core.ToolCall) (core.ToolResult, error) {
				time.Sleep(20 * time.Millisecond)
				return core.ToolResult{ToolCallID: call.ID, Name: call.Name, OK: true, Content: "slow"}, nil
			},
		},
		{
			Spec: core.ToolSpec{Name: "fast"},
			Executor: func(ctx context.Context, call core.ToolCall) (core.ToolResult, error) {
				return core.ToolResult{ToolCallID: call.ID, Name: call.Name, OK: true, Content: "fast"}, nil
			},
		},
	}
	var transcript []core.Message
	if err := Run(context.Background(), RunConfig{Provider: prov, Tools: tools, MaxParallelTools: 2}, &transcript, nil); err != nil {
		t.Fatal(err)
	}
	if len(transcript) != 4 {
		t.Fatalf("transcript length = %d, want 4: %#v", len(transcript), transcript)
	}
	if transcript[1].ToolCallID != "slow" || transcript[2].ToolCallID != "fast" {
		t.Fatalf("tool result order was not deterministic: %#v", transcript)
	}
	if transcript[3].Content != "done" {
		t.Fatalf("agent did not continue after tools: %#v", transcript)
	}
}

func TestRunUnknownTool(t *testing.T) {
	call := core.ToolCall{ID: "call-1", Name: "missing"}
	prov := fake.New(
		[]provider.Event{
			provider.ResponseStart("test-model"),
			provider.ResponseEnd(core.NewAssistantMessage("", []core.ToolCall{call}), "tool_calls"),
		},
		[]provider.Event{
			provider.ResponseStart("test-model"),
			provider.ResponseEnd(core.NewAssistantMessage("recovered", nil), "stop"),
		},
	)
	var transcript []core.Message
	if err := Run(context.Background(), RunConfig{Provider: prov}, &transcript, nil); err != nil {
		t.Fatal(err)
	}
	if len(transcript) < 2 || transcript[1].OK || transcript[1].Error != "Unknown tool: missing" {
		t.Fatalf("missing tool result not recorded: %#v", transcript)
	}
}

func sameEvents(a, b []EventType) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
