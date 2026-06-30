package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"

	"github.com/idityage/goagent/core"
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
	endpoint, err := resolveURL(p.config.BaseURL)
	if err != nil {
		return err
	}

	attempt := 0
	for {
		creds, err := p.config.Credentials.Resolve(ctx)
		if err != nil {
			_ = emit(provider.Error(err.Error(), core.JSONObject{"attempts": attempt + 1}))
			return nil
		}
		emittedContent, err := p.streamOnce(ctx, endpoint, body, req, creds, emit)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		statusErr := statusError{}
		reason := "network error"
		data := core.JSONObject{"error": err.Error(), "error_type": fmt.Sprintf("%T", err)}
		retryableStatus := false
		if asStatusError(err, &statusErr) {
			reason = fmt.Sprintf("HTTP %d", statusErr.statusCode)
			data = core.JSONObject{"status_code": statusErr.statusCode, "body": statusErr.body}
			retryableStatus = isRetryableStatus(statusErr.statusCode, statusErr.body)
		}
		if emittedContent || attempt >= p.config.MaxRetries || (statusErr.statusCode != 0 && !retryableStatus) {
			message := err.Error()
			if statusErr.statusCode != 0 {
				message = codexHTTPErrorMessage(statusErr.statusCode, statusErr.body)
			}
			_ = emit(provider.Error(message, core.JSONObject{"attempts": attempt + 1, "cause": data}))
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

func (p *Provider) streamOnce(ctx context.Context, endpoint string, body []byte, req provider.Request, creds Credentials, emit provider.EventSink) (bool, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	for key, value := range buildHeaders(p.config, creds) {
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
	return parseEvents(ctx, resp.Body, emit)
}

func buildPayload(req provider.Request, config Config) (map[string]any, error) {
	input, err := messagesToInput(req.Messages)
	if err != nil {
		return nil, err
	}
	instructions := req.System
	if instructions == "" {
		instructions = "You are a helpful assistant."
	}
	payload := map[string]any{
		"model":               req.Model,
		"store":               false,
		"stream":              true,
		"instructions":        instructions,
		"input":               input,
		"text":                map[string]any{"verbosity": "low"},
		"include":             []string{"reasoning.encrypted_content"},
		"tool_choice":         "auto",
		"parallel_tool_calls": true,
	}
	if config.ReasoningEffort != "" {
		payload["reasoning"] = map[string]any{
			"effort":  config.ReasoningEffort,
			"summary": config.ReasoningSummary,
		}
	}
	if len(req.Tools) > 0 {
		tools := make([]map[string]any, 0, len(req.Tools))
		for _, tool := range req.Tools {
			tools = append(tools, map[string]any{
				"type":        "function",
				"name":        tool.Name,
				"description": tool.Description,
				"parameters":  tool.InputSchema,
				"strict":      nil,
			})
		}
		payload["tools"] = tools
	}
	return payload, nil
}

func messagesToInput(messages []core.Message) ([]any, error) {
	items := make([]any, 0, len(messages))
	assistantIndex := 0
	for _, msg := range messages {
		switch msg.Role {
		case core.RoleUser:
			items = append(items, map[string]any{
				"role":    "user",
				"content": []map[string]any{{"type": "input_text", "text": msg.Content}},
			})
		case core.RoleAssistant:
			if msg.Content != "" {
				items = append(items, map[string]any{
					"type":   "message",
					"role":   "assistant",
					"status": "completed",
					"id":     "msg_" + strconv.Itoa(assistantIndex),
					"content": []map[string]any{{
						"type":        "output_text",
						"text":        msg.Content,
						"annotations": []any{},
					}},
				})
				assistantIndex++
			}
			for _, call := range msg.ToolCalls {
				callID, itemID := splitToolCallID(call.ID)
				args, err := json.Marshal(call.Arguments)
				if err != nil {
					return nil, err
				}
				item := map[string]any{
					"type":      "function_call",
					"call_id":   callID,
					"name":      call.Name,
					"arguments": string(args),
				}
				if itemID != "" {
					item["id"] = itemID
				}
				items = append(items, item)
			}
		case core.RoleTool:
			callID, _ := splitToolCallID(msg.ToolCallID)
			items = append(items, map[string]any{
				"type":    "function_call_output",
				"call_id": callID,
				"output":  msg.Content,
			})
		default:
			return nil, fmt.Errorf("unsupported message role %q", msg.Role)
		}
	}
	return items, nil
}

func buildHeaders(config Config, creds Credentials) map[string]string {
	headers := map[string]string{
		"Authorization":      "Bearer " + creds.AccessToken,
		"chatgpt-account-id": creds.AccountID,
		"originator":         config.Originator,
		"User-Agent":         fmt.Sprintf("goagent (%s; %s)", runtime.GOOS, runtime.GOARCH),
		"OpenAI-Beta":        "responses=experimental",
		"accept":             "text/event-stream",
		"content-type":       "application/json",
	}
	for key, value := range config.Headers {
		headers[key] = value
	}
	return headers
}

func resolveURL(base string) (string, error) {
	normalized := strings.TrimRight(base, "/")
	switch {
	case strings.HasSuffix(normalized, "/codex/responses"):
		return normalized, nil
	case strings.HasSuffix(normalized, "/codex"):
		return normalized + "/responses", nil
	default:
		return url.JoinPath(normalized, "codex", "responses")
	}
}

type statusError struct {
	statusCode int
	body       string
}

func (e statusError) Error() string {
	return fmt.Sprintf("OpenAI Codex request failed with status %d", e.statusCode)
}

func asStatusError(err error, target *statusError) bool {
	if e, ok := err.(statusError); ok {
		*target = e
		return true
	}
	return false
}

func splitToolCallID(value string) (string, string) {
	callID, itemID, found := strings.Cut(value, "|")
	if !found {
		return value, ""
	}
	return callID, itemID
}
