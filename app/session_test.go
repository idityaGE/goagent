package app

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/idityage/goagent/agent"
	"github.com/idityage/goagent/core"
	"github.com/idityage/goagent/provider"
	"github.com/idityage/goagent/providers/fake"
	"github.com/idityage/goagent/session"
)

func TestCodingSessionPromptPersistsTranscriptAndAuditEvents(t *testing.T) {
	call := core.ToolCall{ID: "call-1", Name: "fake_tool"}
	modelProvider := fake.New(
		[]provider.Event{
			provider.ResponseStart("test-model"),
			provider.ResponseEnd(core.NewAssistantMessage("using tool", []core.ToolCall{call}), "tool_calls"),
		},
		[]provider.Event{
			provider.ResponseStart("test-model"),
			provider.ResponseEnd(core.NewAssistantMessage("done", nil), "stop"),
		},
	)
	tool := agent.Tool{
		Spec: core.ToolSpec{Name: "fake_tool"},
		Executor: func(context.Context, core.ToolCall) (core.ToolResult, error) {
			return core.ToolResult{OK: true, Content: "result"}, nil
		},
	}
	home := t.TempDir()
	root := t.TempDir()
	codingSession, err := Load(context.Background(), SessionConfig{
		Home: home, WorkspaceRoot: root, SessionID: "test-session",
		ProviderName: "test", Model: "test-model", Provider: modelProvider,
		Tools: []agent.Tool{tool},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := codingSession.Prompt(context.Background(), "hello", nil); err != nil {
		t.Fatal(err)
	}
	entries, err := codingSession.Store.Load()
	if err != nil {
		t.Fatal(err)
	}
	messages := session.ReplayMessages(entries)
	if len(messages) != 4 || messages[0].Content != "hello" || messages[3].Content != "done" {
		t.Fatalf("messages = %#v", messages)
	}
	toolEvents := 0
	for _, entry := range entries {
		if entry.Type == session.EntryToolEvent {
			toolEvents++
		}
	}
	if toolEvents != 2 {
		t.Fatalf("tool events = %d", toolEvents)
	}
	record, ok, err := codingSession.Index.Load("test-session")
	if err != nil || !ok || record.Path != filepath.Join(home, "sessions", "test-session.jsonl") {
		t.Fatalf("record = %#v, ok = %v, err = %v", record, ok, err)
	}
}
