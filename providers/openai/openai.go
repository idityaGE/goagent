package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/idityage/goagent/core"
	"github.com/idityage/goagent/internal/sse"
	"github.com/idityage/goagent/provider"
)

type Provider struct {
	config Config
}

func New(config Config) *Provider {
	return &Provider{config: config.withDefaults()}
}

func (p *Provider) Stream(ctx context.Context, req provider.Request, emit provider.EventSink) error {
	payload, err := buildPayload(req, p.config)
	if err != nil {
		return err
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	endpoint, err := url.JoinPath(strings.TrimRight(p.config.BaseURL, "/"), "chat/completions")
	if err != nil {
		return err
	}

	attempt := 0
	for {
		emittedContent, err := p.streamOnce(ctx, endpoint, body, req, emit)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}

		statusErr := statusError{}
		retryableStatus := false
		reason := "network error"
		data := core.JSONObject{"error": err.Error(), "error_type": fmt.Sprintf("%T", err)}
		if asStatusError(err, &statusErr) {
			retryableStatus = provider.IsTransientStatus(statusErr.statusCode)
			reason = fmt.Sprintf("HTTP %d", statusErr.statusCode)
			data = core.JSONObject{"status_code": statusErr.statusCode, "body": statusErr.body}
		}
		if emittedContent || attempt >= p.config.MaxRetries || (statusErr.statusCode != 0 && !retryableStatus) {
			_ = emit(provider.Error(err.Error(), core.JSONObject{"attempts": attempt + 1, "cause": data}))
			return nil
		}
		delay := provider.RetryDelay(attempt, p.config.MaxRetryDelay)
		if err := emit(provider.RetryEvent(attempt, p.config.MaxRetries, delay, reason, data)); err != nil {
			return err
		}
		attempt++
		if !provider.WaitRetry(ctx, delay) {
			return ctx.Err()
		}
	}
}

func (p *Provider) streamOnce(ctx context.Context, endpoint string, body []byte, req provider.Request, emit provider.EventSink) (bool, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if p.config.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+p.config.APIKey)
	}
	for key, value := range p.config.Headers {
		httpReq.Header.Set(key, value)
	}

	resp, err := p.config.HTTPClient.Do(httpReq)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
		return false, statusError{statusCode: resp.StatusCode, body: string(data)}
	}
	if err := emit(provider.ResponseStart(req.Model)); err != nil {
		return false, err
	}

	var content strings.Builder
	builders := map[int]*toolCallBuilder{}
	finishReason := ""
	emittedContent := false

	scanner := sse.New(resp.Body)
	for {
		line, ok, err := scanner.Next(ctx)
		if err != nil {
			return emittedContent, err
		}
		if !ok {
			break
		}
		if line == "[DONE]" {
			break
		}
		var chunk chatChunk
		if err := json.Unmarshal([]byte(line), &chunk); err != nil {
			return emittedContent, fmt.Errorf("provider returned invalid JSON chunk: %w", err)
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		choice := chunk.Choices[0]
		if choice.FinishReason != "" {
			finishReason = choice.FinishReason
		}
		if choice.Delta.Content != "" {
			emittedContent = true
			content.WriteString(choice.Delta.Content)
			if err := emit(provider.TextDelta(choice.Delta.Content)); err != nil {
				return emittedContent, err
			}
		}
		if thinking := choice.Delta.thinkingText(); thinking != "" {
			emittedContent = true
			if err := emit(provider.ThinkingDelta(thinking)); err != nil {
				return emittedContent, err
			}
		}
		for _, delta := range choice.Delta.ToolCalls {
			emittedContent = true
			builder := builders[delta.Index]
			if builder == nil {
				builder = &toolCallBuilder{}
				builders[delta.Index] = builder
			}
			builder.add(delta)
		}
	}

	toolCalls := make([]core.ToolCall, 0, len(builders))
	for i := 0; i < len(builders); i++ {
		if builder := builders[i]; builder != nil {
			call := builder.build(i)
			toolCalls = append(toolCalls, call)
			if err := emit(provider.ToolCall(call)); err != nil {
				return emittedContent, err
			}
		}
	}
	message := core.NewAssistantMessage(content.String(), toolCalls)
	return emittedContent, emit(provider.ResponseEnd(message, finishReason))
}

type statusError struct {
	statusCode int
	body       string
}

func (e statusError) Error() string {
	return fmt.Sprintf("provider request failed with status %d", e.statusCode)
}

func asStatusError(err error, target *statusError) bool {
	if e, ok := err.(statusError); ok {
		*target = e
		return true
	}
	return false
}

func buildPayload(req provider.Request, config Config) (map[string]any, error) {
	messages := make([]map[string]any, 0, len(req.Messages)+1)
	messages = append(messages, map[string]any{"role": "system", "content": req.System})
	for _, msg := range req.Messages {
		item, err := messageToOpenAI(msg)
		if err != nil {
			return nil, err
		}
		messages = append(messages, item)
	}
	payload := map[string]any{
		"model":    req.Model,
		"stream":   true,
		"messages": messages,
	}
	if config.ReasoningEffort != "" {
		if config.ReasoningEffortParameter == "reasoning.effort" {
			payload["reasoning"] = map[string]any{"effort": config.ReasoningEffort}
		} else {
			payload["reasoning_effort"] = config.ReasoningEffort
		}
	}
	if len(req.Tools) > 0 {
		tools := make([]map[string]any, 0, len(req.Tools))
		for _, tool := range req.Tools {
			tools = append(tools, map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        tool.Name,
					"description": tool.Description,
					"parameters":  tool.InputSchema,
				},
			})
		}
		payload["tools"] = tools
	}
	return payload, nil
}

func messageToOpenAI(msg core.Message) (map[string]any, error) {
	switch msg.Role {
	case core.RoleUser:
		return map[string]any{"role": "user", "content": msg.Content}, nil
	case core.RoleAssistant:
		item := map[string]any{"role": "assistant", "content": msg.Content}
		if len(msg.ToolCalls) > 0 {
			calls := make([]map[string]any, 0, len(msg.ToolCalls))
			for _, call := range msg.ToolCalls {
				args, err := json.Marshal(call.Arguments)
				if err != nil {
					return nil, err
				}
				calls = append(calls, map[string]any{
					"id":   call.ID,
					"type": "function",
					"function": map[string]any{
						"name":      call.Name,
						"arguments": string(args),
					},
				})
			}
			item["tool_calls"] = calls
		}
		return item, nil
	case core.RoleTool:
		return map[string]any{
			"role":         "tool",
			"tool_call_id": msg.ToolCallID,
			"name":         msg.Name,
			"content":      msg.Content,
		}, nil
	default:
		return nil, fmt.Errorf("unsupported message role %q", msg.Role)
	}
}

type chatChunk struct {
	Choices []struct {
		FinishReason string    `json:"finish_reason"`
		Delta        chatDelta `json:"delta"`
	} `json:"choices"`
}

type chatDelta struct {
	Content          string          `json:"content"`
	Reasoning        string          `json:"reasoning"`
	ReasoningContent string          `json:"reasoning_content"`
	Thinking         string          `json:"thinking"`
	ToolCalls        []toolCallDelta `json:"tool_calls"`
}

func (d chatDelta) thinkingText() string {
	if d.ReasoningContent != "" {
		return d.ReasoningContent
	}
	if d.Reasoning != "" {
		return d.Reasoning
	}
	return d.Thinking
}

type toolCallDelta struct {
	Index    int    `json:"index"`
	ID       string `json:"id"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type toolCallBuilder struct {
	id        string
	name      string
	arguments strings.Builder
}

func (b *toolCallBuilder) add(delta toolCallDelta) {
	if delta.ID != "" {
		b.id = delta.ID
	}
	if delta.Function.Name != "" {
		b.name = delta.Function.Name
	}
	if delta.Function.Arguments != "" {
		b.arguments.WriteString(delta.Function.Arguments)
	}
}

func (b *toolCallBuilder) build(index int) core.ToolCall {
	raw := b.arguments.String()
	args := core.JSONObject{}
	if raw != "" {
		if err := json.Unmarshal([]byte(raw), &args); err != nil {
			args = core.JSONObject{"_raw_arguments": raw}
		}
	}
	id := b.id
	if id == "" {
		id = "tool-call-" + strconv.Itoa(index)
	}
	return core.ToolCall{ID: id, Name: b.name, Arguments: args}
}
