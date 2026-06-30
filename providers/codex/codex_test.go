package codex

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/idityage/goagent/core"
	"github.com/idityage/goagent/provider"
)

func TestProviderFormatsRequestHeadersAndStreamsEvents(t *testing.T) {
	var requestBody map[string]any
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != "https://chatgpt.test/backend-api/codex/responses" {
			t.Fatalf("url = %s", r.URL.String())
		}
		if got := r.Header.Get("Authorization"); got != "Bearer access-token" {
			t.Fatalf("authorization = %q", got)
		}
		if got := r.Header.Get("chatgpt-account-id"); got != "account-1" {
			t.Fatalf("account id = %q", got)
		}
		if got := r.Header.Get("OpenAI-Beta"); got != "responses=experimental" {
			t.Fatalf("beta header = %q", got)
		}
		if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
			t.Fatal(err)
		}
		body := strings.Join([]string{
			`data: {"type":"response.output_text.delta","delta":"hi "}`,
			"",
			`data: {"type":"response.output_item.added","output_index":1,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"read"}}`,
			"",
			`data: {"type":"response.function_call_arguments.delta","output_index":1,"delta":"{\"path\""}`,
			"",
			`data: {"type":"response.function_call_arguments.done","output_index":1,"arguments":"{\"path\":\"README.md\"}"}`,
			"",
			`data: {"type":"response.output_item.done","output_index":1,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"read","arguments":"{\"path\":\"README.md\"}"}}`,
			"",
			`data: {"type":"response.completed","response":{"status":"completed"}}`,
			"",
			`data: [DONE]`,
			"",
		}, "\n")
		return response(http.StatusOK, body), nil
	})}
	prov := New(Config{
		BaseURL:    "https://chatgpt.test/backend-api",
		HTTPClient: client,
		Credentials: CredentialResolverFunc(func(ctx context.Context) (Credentials, error) {
			return Credentials{AccessToken: "access-token", AccountID: "account-1"}, nil
		}),
		MaxRetries: 0,
	})

	req := provider.Request{
		Model:  "gpt-5.5",
		System: "system",
		Messages: []core.Message{
			core.NewUserMessage("hello"),
			core.NewAssistantMessage("I will read", []core.ToolCall{{ID: "call_0|fc_0", Name: "read", Arguments: core.JSONObject{"path": "go.mod"}}}),
			core.NewToolResultMessage(core.ToolResult{ToolCallID: "call_0|fc_0", Name: "read", OK: true, Content: "module test"}),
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
	if requestBody["model"] != "gpt-5.5" || requestBody["instructions"] != "system" {
		t.Fatalf("bad request body: %#v", requestBody)
	}
	input := requestBody["input"].([]any)
	if len(input) != 4 {
		t.Fatalf("input length = %d body=%#v", len(input), requestBody)
	}
	if len(events) != 4 {
		t.Fatalf("events = %#v", events)
	}
	if events[1].Type != provider.EventTextDelta || events[1].Delta != "hi " {
		t.Fatalf("text event = %#v", events[1])
	}
	if events[2].ToolCall.ID != "call_1|fc_1" || events[2].ToolCall.Arguments["path"] != "README.md" {
		t.Fatalf("tool event = %#v", events[2])
	}
	if events[3].Assistant.Content != "hi " || events[3].FinishReason != "completed" {
		t.Fatalf("response end = %#v", events[3])
	}
}

func TestProviderRetriesTransientStatusButNotTerminalQuota(t *testing.T) {
	calls := 0
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return response(http.StatusTooManyRequests, `{"error":{"message":"try later"}}`), nil
		}
		return response(http.StatusTooManyRequests, `{"error":{"message":"insufficient_quota"}}`), nil
	})}
	prov := New(Config{
		BaseURL:       "https://chatgpt.test/backend-api",
		HTTPClient:    client,
		MaxRetries:    2,
		MaxRetryDelay: 1,
		Credentials: CredentialResolverFunc(func(ctx context.Context) (Credentials, error) {
			return Credentials{AccessToken: "token", AccountID: "acct"}, nil
		}),
	})
	var retries int
	var errors int
	if err := prov.Stream(context.Background(), provider.Request{Model: "model"}, func(event provider.Event) error {
		if event.Type == provider.EventRetry {
			retries++
		}
		if event.Type == provider.EventError {
			errors++
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if calls != 2 || retries != 1 || errors != 1 {
		t.Fatalf("calls=%d retries=%d errors=%d", calls, retries, errors)
	}
}

func TestAccountIDFromAccessToken(t *testing.T) {
	payload := map[string]any{
		AccountClaim: map[string]any{"chatgpt_account_id": " account-id "},
	}
	payloadJSON, _ := json.Marshal(payload)
	token := "header." + base64.RawURLEncoding.EncodeToString(payloadJSON) + ".sig"
	if got := AccountIDFromAccessToken(token); got != "account-id" {
		t.Fatalf("account id = %q", got)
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
