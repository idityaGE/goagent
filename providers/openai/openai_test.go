package openai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/idityage/goagent/core"
	"github.com/idityage/goagent/provider"
)

func TestProviderStreamsTextAndToolCalls(t *testing.T) {
	var requestBody map[string]any
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer token" {
			t.Fatalf("authorization = %q", got)
		}
		if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
			t.Fatal(err)
		}
		body := `data: {"choices":[{"delta":{"content":"hi "}}]}` + "\n\n" +
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call-1","function":{"name":"read","arguments":"{\"path\""}}]}}]}` + "\n\n" +
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":":\"README.md\"}"}}]},"finish_reason":"tool_calls"}]}` + "\n\n" +
			"data: [DONE]\n\n"
		return response(http.StatusOK, body), nil
	})}

	prov := New(Config{BaseURL: "https://example.test/v1", APIKey: "token", HTTPClient: client, MaxRetries: 0})
	req := provider.Request{
		Model:  "model",
		System: "system",
		Messages: []core.Message{
			core.NewUserMessage("hello"),
		},
		Tools: []core.ToolSpec{{Name: "read", Description: "read", InputSchema: core.JSONObject{"type": "object"}}},
	}
	var events []provider.Event
	if err := prov.Stream(context.Background(), req, func(event provider.Event) error {
		events = append(events, event)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if requestBody["model"] != "model" || requestBody["stream"] != true {
		t.Fatalf("bad payload: %#v", requestBody)
	}
	if len(events) != 4 {
		t.Fatalf("events = %#v", events)
	}
	if events[1].Type != provider.EventTextDelta || events[1].Delta != "hi " {
		t.Fatalf("text event = %#v", events[1])
	}
	if events[2].ToolCall.Name != "read" || events[2].ToolCall.Arguments["path"] != "README.md" {
		t.Fatalf("tool call event = %#v", events[2])
	}
	if events[3].Assistant.Content != "hi " || len(events[3].Assistant.ToolCalls) != 1 {
		t.Fatalf("response end = %#v", events[3])
	}
}

func TestProviderRetriesTransientStatus(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return response(http.StatusTooManyRequests, "busy"), nil
		}
		body := `data: {"choices":[{"delta":{"content":"ok"},"finish_reason":"stop"}]}` + "\n\n" +
			"data: [DONE]\n\n"
		return response(http.StatusOK, body), nil
	})}

	prov := New(Config{BaseURL: "https://example.test/v1", HTTPClient: client, MaxRetries: 1, MaxRetryDelay: 1})
	var retries int
	err := prov.Stream(context.Background(), provider.Request{Model: "model"}, func(event provider.Event) error {
		if event.Type == provider.EventRetry {
			retries++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || retries != 1 {
		t.Fatalf("calls=%d retries=%d", calls, retries)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func response(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}
