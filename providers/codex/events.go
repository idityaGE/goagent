package codex

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/idityage/goagent/core"
	"github.com/idityage/goagent/provider"
)

func parseEvents(ctx context.Context, r io.Reader, emit provider.EventSink) (bool, error) {
	content := strings.Builder{}
	toolCalls := []core.ToolCall{}
	state := newToolState()
	finishReason := ""
	emittedContent := false

	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var dataLines []string
	flush := func() error {
		if len(dataLines) == 0 {
			return nil
		}
		raw := strings.TrimSpace(strings.Join(dataLines, "\n"))
		dataLines = nil
		if raw == "" || raw == "[DONE]" {
			return nil
		}
		var event map[string]any
		if err := json.Unmarshal([]byte(raw), &event); err != nil {
			return fmt.Errorf("OpenAI Codex returned invalid JSON event: %w", err)
		}
		eventType, _ := event["type"].(string)
		switch eventType {
		case "error":
			return emit(provider.Error(errorMessage(event, "OpenAI Codex returned an error"), core.JSONObject{"event": event}))
		case "response.failed":
			return emit(provider.Error(responseErrorMessage(event), core.JSONObject{"event": event}))
		case "response.output_item.added":
			if item := objectValue(event["item"]); stringValue(item["type"]) == "function_call" {
				state.track(toolBuilderFromItem(item), event)
			}
		case "response.function_call_arguments.delta":
			if builder := state.forEvent(event); builder != nil {
				if delta := stringValue(event["delta"]); delta != "" {
					builder.arguments.WriteString(delta)
				}
			}
		case "response.function_call_arguments.done":
			if builder := state.forEvent(event); builder != nil {
				if args := stringValue(event["arguments"]); args != "" {
					builder.arguments.Reset()
					builder.arguments.WriteString(args)
				}
			}
		case "response.output_text.delta":
			if delta := stringValue(event["delta"]); delta != "" {
				emittedContent = true
				content.WriteString(delta)
				if err := emit(provider.TextDelta(delta)); err != nil {
					return err
				}
			}
		case "response.reasoning.delta", "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
			if delta := stringValue(event["delta"]); delta != "" {
				if err := emit(provider.ThinkingDelta(delta)); err != nil {
					return err
				}
			}
		case "response.output_item.done", "response.output_item.completed":
			item := objectValue(event["item"])
			switch stringValue(item["type"]) {
			case "function_call":
				builder := state.forEvent(event)
				if builder == nil {
					builder = toolBuilderFromItem(item)
					state.track(builder, event)
				} else {
					builder.updateFromItem(item)
				}
				if args := stringValue(item["arguments"]); args != "" {
					builder.arguments.Reset()
					builder.arguments.WriteString(args)
				}
				call := builder.build()
				toolCalls = append(toolCalls, call)
				state.untrack(builder)
				emittedContent = true
				if err := emit(provider.ToolCall(call)); err != nil {
					return err
				}
			case "message":
				if content.Len() == 0 {
					if text := textFromDoneMessage(item); text != "" {
						emittedContent = true
						content.WriteString(text)
						if err := emit(provider.TextDelta(text)); err != nil {
							return err
						}
					}
				}
			}
		case "response.done", "response.completed", "response.incomplete":
			finishReason = finishReasonFromResponse(event)
		}
		return nil
	}

	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return emittedContent, err
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			if err := flush(); err != nil {
				return emittedContent, err
			}
			if finishReason != "" {
				break
			}
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if value == "[DONE]" {
			break
		}
		dataLines = append(dataLines, value)
	}
	if err := scanner.Err(); err != nil {
		return emittedContent, err
	}
	if err := flush(); err != nil {
		return emittedContent, err
	}
	message := core.NewAssistantMessage(content.String(), toolCalls)
	return emittedContent, emit(provider.ResponseEnd(message, finishReason))
}

type toolBuilder struct {
	callID    string
	itemID    string
	name      string
	arguments strings.Builder
}

func toolBuilderFromItem(item map[string]any) *toolBuilder {
	callID := stringValue(item["call_id"])
	if callID == "" {
		callID = "call_0"
	}
	return &toolBuilder{
		callID: callID,
		itemID: stringValue(item["id"]),
		name:   stringValue(item["name"]),
	}
}

func (b *toolBuilder) updateFromItem(item map[string]any) {
	if callID := stringValue(item["call_id"]); callID != "" {
		b.callID = callID
	}
	if itemID := stringValue(item["id"]); itemID != "" {
		b.itemID = itemID
	}
	if name := stringValue(item["name"]); name != "" {
		b.name = name
	}
}

func (b *toolBuilder) build() core.ToolCall {
	raw := b.arguments.String()
	args := core.JSONObject{}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &args); err != nil {
			args = core.JSONObject{"_raw_arguments": raw}
		}
	}
	itemID := b.itemID
	if itemID == "" {
		itemID = "fc_" + b.callID
	}
	return core.ToolCall{ID: b.callID + "|" + itemID, Name: b.name, Arguments: args}
}

type toolState struct {
	active        []*toolBuilder
	byItemID      map[string]*toolBuilder
	byCallID      map[string]*toolBuilder
	byOutputIndex map[int]*toolBuilder
}

func newToolState() *toolState {
	return &toolState{
		byItemID:      map[string]*toolBuilder{},
		byCallID:      map[string]*toolBuilder{},
		byOutputIndex: map[int]*toolBuilder{},
	}
}

func (s *toolState) track(builder *toolBuilder, event map[string]any) {
	if !containsBuilder(s.active, builder) {
		s.active = append(s.active, builder)
	}
	if builder.itemID != "" {
		s.byItemID[builder.itemID] = builder
	}
	if builder.callID != "" {
		s.byCallID[builder.callID] = builder
	}
	if index, ok := eventOutputIndex(event); ok {
		s.byOutputIndex[index] = builder
	}
}

func (s *toolState) untrack(builder *toolBuilder) {
	for i, candidate := range s.active {
		if candidate == builder {
			s.active = append(s.active[:i], s.active[i+1:]...)
			break
		}
	}
	if builder.itemID != "" && s.byItemID[builder.itemID] == builder {
		delete(s.byItemID, builder.itemID)
	}
	if builder.callID != "" && s.byCallID[builder.callID] == builder {
		delete(s.byCallID, builder.callID)
	}
	for index, candidate := range s.byOutputIndex {
		if candidate == builder {
			delete(s.byOutputIndex, index)
		}
	}
}

func (s *toolState) forEvent(event map[string]any) *toolBuilder {
	if itemID := eventItemID(event); itemID != "" {
		if builder := s.byItemID[itemID]; builder != nil {
			return builder
		}
	}
	if callID := eventCallID(event); callID != "" {
		if builder := s.byCallID[callID]; builder != nil {
			return builder
		}
	}
	if index, ok := eventOutputIndex(event); ok {
		if builder := s.byOutputIndex[index]; builder != nil {
			return builder
		}
	}
	if len(s.active) == 1 {
		return s.active[0]
	}
	return nil
}

func eventItemID(event map[string]any) string {
	if itemID := stringValue(event["item_id"]); itemID != "" {
		return itemID
	}
	return stringValue(objectValue(event["item"])["id"])
}

func eventCallID(event map[string]any) string {
	if callID := stringValue(event["call_id"]); callID != "" {
		return callID
	}
	return stringValue(objectValue(event["item"])["call_id"])
}

func eventOutputIndex(event map[string]any) (int, bool) {
	switch v := event["output_index"].(type) {
	case int:
		return v, true
	case float64:
		return int(v), v == float64(int(v))
	default:
		return 0, false
	}
}

func textFromDoneMessage(item map[string]any) string {
	content, ok := item["content"].([]any)
	if !ok {
		return ""
	}
	var out strings.Builder
	for _, part := range content {
		obj := objectValue(part)
		switch stringValue(obj["type"]) {
		case "output_text":
			out.WriteString(stringValue(obj["text"]))
		case "refusal":
			out.WriteString(stringValue(obj["refusal"]))
		}
	}
	return out.String()
}

func finishReasonFromResponse(event map[string]any) string {
	return stringValue(objectValue(event["response"])["status"])
}

func responseErrorMessage(event map[string]any) string {
	errorObj := objectValue(objectValue(event["response"])["error"])
	if message := stringValue(errorObj["message"]); message != "" {
		return message
	}
	if code := stringValue(errorObj["code"]); code != "" {
		return "OpenAI Codex response failed: " + code
	}
	return "OpenAI Codex response failed"
}

func errorMessage(event map[string]any, fallback string) string {
	if message := stringValue(event["message"]); message != "" {
		return message
	}
	if code := stringValue(event["code"]); code != "" {
		return code
	}
	return fallback
}

func codexHTTPErrorMessage(statusCode int, body string) string {
	prefix := fmt.Sprintf("OpenAI Codex request failed with status %d", statusCode)
	if detail := httpErrorDetail(body); detail != "" {
		return prefix + ": " + detail
	}
	return prefix
}

func httpErrorDetail(body string) string {
	var parsed map[string]any
	if err := json.Unmarshal([]byte(body), &parsed); err == nil {
		if detail := errorDetail(parsed); detail != "" {
			return detail
		}
	}
	body = strings.TrimSpace(body)
	if len(body) > 1000 {
		return body[:1000]
	}
	return body
}

func errorDetail(value map[string]any) string {
	if nested := objectValue(value["error"]); len(nested) > 0 {
		if message := stringValue(nested["message"]); message != "" {
			return message
		}
		if code := stringValue(nested["code"]); code != "" {
			return code
		}
	}
	for _, key := range []string{"message", "detail", "error"} {
		if detail := stringValue(value[key]); detail != "" {
			return detail
		}
		if nested := objectValue(value[key]); len(nested) > 0 {
			if detail := errorDetail(nested); detail != "" {
				return detail
			}
		}
	}
	return ""
}

func isRetryableStatus(statusCode int, body string) bool {
	if statusCode == 429 && terminalRateLimit(body) {
		return false
	}
	return statusCode == 408 || statusCode == 409 || statusCode == 425 || statusCode == 429 || statusCode >= 500
}

func terminalRateLimit(body string) bool {
	normalized := strings.ToLower(body)
	for _, marker := range []string{
		"gousagelimiterror",
		"freeusagelimiterror",
		"monthly usage limit reached",
		"available balance",
		"insufficient_quota",
		"out of budget",
		"quota exceeded",
		"billing",
	} {
		if strings.Contains(normalized, marker) {
			return true
		}
	}
	return false
}

func stringValue(value any) string {
	text, _ := value.(string)
	return text
}

func objectValue(value any) map[string]any {
	obj, _ := value.(map[string]any)
	return obj
}

func containsBuilder(items []*toolBuilder, target *toolBuilder) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}
