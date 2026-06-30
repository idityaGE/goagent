package agent

import (
	"context"
	"fmt"
	"sync"

	"github.com/idityage/goagent/core"
	"github.com/idityage/goagent/provider"
)

const defaultMaxParallelTools = 4

type RunConfig struct {
	Provider         provider.ModelProvider
	Model            string
	System           string
	Tools            []Tool
	MaxTurns         int
	MaxParallelTools int
}

func Run(ctx context.Context, cfg RunConfig, transcript *[]core.Message, emit EventSink) error {
	if emit == nil {
		emit = func(Event) error { return nil }
	}
	if cfg.Provider == nil {
		return fmt.Errorf("agent provider is required")
	}
	if transcript == nil {
		return fmt.Errorf("transcript is required")
	}
	if cfg.MaxTurns < 0 {
		return fmt.Errorf("max turns must not be negative")
	}
	maxParallelTools := cfg.MaxParallelTools
	if maxParallelTools <= 0 {
		maxParallelTools = defaultMaxParallelTools
	}

	if err := emit(Event{Type: EventAgentStart}); err != nil {
		return err
	}
	defer func() { _ = emit(Event{Type: EventAgentEnd}) }()

	toolsByName := map[string]Tool{}
	toolSpecs := make([]core.ToolSpec, 0, len(cfg.Tools))
	for _, tool := range cfg.Tools {
		toolsByName[tool.Spec.Name] = tool
		toolSpecs = append(toolSpecs, tool.Spec)
	}

	for turn := 1; cfg.MaxTurns == 0 || turn <= cfg.MaxTurns; turn++ {
		if err := ctx.Err(); err != nil {
			_ = emit(Event{Type: EventError, Text: "Agent run cancelled", Recoverable: true})
			return err
		}
		if err := emit(Event{Type: EventTurnStart, Turn: turn}); err != nil {
			return err
		}

		assistant, sawProviderError, err := streamTurn(ctx, cfg, *transcript, toolSpecs, emit)
		if err != nil {
			_ = emit(Event{Type: EventError, Text: err.Error(), Recoverable: false})
			_ = emit(Event{Type: EventTurnEnd, Turn: turn})
			return err
		}
		if assistant.Role == core.RoleAssistant {
			*transcript = append(*transcript, assistant)
		}
		if assistant.Role != core.RoleAssistant {
			_ = emit(Event{Type: EventTurnEnd, Turn: turn})
			if sawProviderError {
				return nil
			}
			_ = emit(Event{Type: EventError, Text: "Provider stream ended without an assistant message"})
			return nil
		}
		if len(assistant.ToolCalls) == 0 {
			return emit(Event{Type: EventTurnEnd, Turn: turn})
		}
		results, err := executeToolCalls(ctx, assistant.ToolCalls, toolsByName, maxParallelTools, emit)
		for _, result := range results {
			*transcript = append(*transcript, core.NewToolResultMessage(result))
		}
		if err != nil {
			_ = emit(Event{Type: EventTurnEnd, Turn: turn})
			return err
		}
		if err := emit(Event{Type: EventTurnEnd, Turn: turn}); err != nil {
			return err
		}
	}

	return emit(Event{
		Type:        EventError,
		Text:        fmt.Sprintf("Agent loop stopped after reaching max_turns=%d", cfg.MaxTurns),
		Recoverable: true,
	})
}

func streamTurn(ctx context.Context, cfg RunConfig, messages []core.Message, tools []core.ToolSpec, emit EventSink) (core.Message, bool, error) {
	var assistant core.Message
	sawProviderError := false
	req := provider.Request{
		Model:    cfg.Model,
		System:   cfg.System,
		Messages: append([]core.Message(nil), messages...),
		Tools:    tools,
	}
	err := cfg.Provider.Stream(ctx, req, func(event provider.Event) error {
		switch event.Type {
		case provider.EventResponseStart:
			return emit(Event{Type: EventMessageStart, MessageRole: core.RoleAssistant})
		case provider.EventTextDelta:
			return emit(Event{Type: EventMessageDelta, Delta: event.Delta})
		case provider.EventThinkingDelta:
			return emit(Event{Type: EventThinkingDelta, Delta: event.Delta})
		case provider.EventRetry:
			return emit(Event{
				Type:        EventRetry,
				Attempt:     event.Attempt,
				MaxAttempts: event.MaxAttempts,
				Delay:       event.Delay,
				Text:        event.Message,
				Data:        event.Data,
			})
		case provider.EventResponseEnd:
			assistant = event.Assistant
			return emit(Event{Type: EventMessageEnd, Message: assistant})
		case provider.EventError:
			sawProviderError = true
			return emit(Event{Type: EventError, Text: event.Message, Data: event.Data})
		case provider.EventToolCall:
			return nil
		default:
			return nil
		}
	})
	return assistant, sawProviderError, err
}

type toolRunResult struct {
	index  int
	result core.ToolResult
}

func executeToolCalls(ctx context.Context, calls []core.ToolCall, tools map[string]Tool, maxParallel int, emit EventSink) ([]core.ToolResult, error) {
	for _, call := range calls {
		if err := emit(Event{Type: EventToolExecutionStart, ToolCall: call}); err != nil {
			return nil, err
		}
	}

	results := make([]core.ToolResult, len(calls))
	sem := make(chan struct{}, maxParallel)
	done := make(chan toolRunResult, len(calls))
	var wg sync.WaitGroup

	for index, call := range calls {
		wg.Add(1)
		go func(index int, call core.ToolCall) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				done <- toolRunResult{index: index, result: cancelledToolResult(call)}
				return
			}
			done <- toolRunResult{index: index, result: executeOneTool(ctx, call, tools)}
		}(index, call)
	}

	go func() {
		wg.Wait()
		close(done)
	}()

	for item := range done {
		results[item.index] = item.result
		if err := emit(Event{Type: EventToolExecutionEnd, Result: item.result}); err != nil {
			return results, err
		}
	}
	if err := ctx.Err(); err != nil {
		_ = emit(Event{Type: EventError, Text: "Agent run cancelled", Recoverable: true})
		return results, err
	}
	return results, nil
}

func executeOneTool(ctx context.Context, call core.ToolCall, tools map[string]Tool) core.ToolResult {
	if err := ctx.Err(); err != nil {
		return cancelledToolResult(call)
	}
	tool, ok := tools[call.Name]
	if !ok || tool.Executor == nil {
		message := "Unknown tool: " + call.Name
		return core.ToolResult{ToolCallID: call.ID, Name: call.Name, OK: false, Content: message, Error: message}
	}
	result, err := tool.Executor(ctx, call)
	if err != nil {
		return core.ToolResult{ToolCallID: call.ID, Name: call.Name, OK: false, Content: err.Error(), Error: err.Error()}
	}
	if result.ToolCallID == "" || result.ToolCallID != call.ID {
		result.ToolCallID = call.ID
	}
	if result.Name == "" {
		result.Name = call.Name
	}
	return result
}

func cancelledToolResult(call core.ToolCall) core.ToolResult {
	message := "Tool call cancelled"
	return core.ToolResult{ToolCallID: call.ID, Name: call.Name, OK: false, Content: message, Error: message}
}
