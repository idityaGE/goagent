package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/idityage/goagent/agent"
	"github.com/idityage/goagent/coding"
	"github.com/idityage/goagent/core"
	"github.com/idityage/goagent/provider"
	"github.com/idityage/goagent/providers/fake"
)

func TestSessionAPIsAndAsync(t *testing.T) {
	home := t.TempDir()
	root := t.TempDir()

	// 1. Create a session to check Info() and ListSessions/LoadLatest
	modelProvider := fake.New(
		[]provider.Event{
			provider.ResponseStart("test-model"),
			provider.ResponseEnd(core.NewAssistantMessage("hello there", nil), "stop"),
		},
	)

	cfg := SessionConfig{
		Home: home, WorkspaceRoot: root, SessionID: "session-abc",
		ProviderName: "fake", Model: "test-model", Provider: modelProvider,
	}

	session, err := Load(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}

	info := session.Info()
	if info.ID != "session-abc" {
		t.Errorf("expected ID session-abc, got %s", info.ID)
	}
	if info.Model != "test-model" {
		t.Errorf("expected model test-model, got %s", info.Model)
	}

	sessions, err := ListSessions(context.Background(), home)
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].ID != "session-abc" {
		t.Errorf("expected 1 session with ID session-abc, got %v", sessions)
	}

	// Load latest
	loaded, err := LoadLatest(context.Background(), SessionConfig{Home: home, WorkspaceRoot: root, Provider: modelProvider})
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ID != "session-abc" {
		t.Errorf("expected loaded session-abc, got %s", loaded.ID)
	}

	// Test PromptAsync
	ch := session.PromptAsync(context.Background(), "hello")
	var events []agent.Event
	var finalErr error
	for ev := range ch {
		if ev.AgentEvent != nil {
			events = append(events, *ev.AgentEvent)
		}
		if ev.Done {
			finalErr = ev.Err
		}
	}
	if finalErr != nil {
		t.Errorf("PromptAsync failed: %v", finalErr)
	}
	if len(events) == 0 {
		t.Errorf("expected prompt events, got none")
	}

	msgs := session.Messages()
	if len(msgs) != 2 || msgs[0].Content != "hello" || msgs[1].Content != "hello there" {
		t.Errorf("expected 2 messages in session, got %v", msgs)
	}
}

func TestPermissionPreviews(t *testing.T) {
	root := t.TempDir()

	// Create a file to test write/edit previews
	filePath := filepath.Join(root, "test.txt")
	if err := os.WriteFile(filePath, []byte("hello line 1\nhello line 2\n"), 0644); err != nil {
		t.Fatal(err)
	}

	var capturedReq coding.PermissionRequest
	policy := coding.PermissionFunc(func(ctx context.Context, req coding.PermissionRequest) error {
		capturedReq = req
		return nil
	})

	tools, err := coding.NewTools(coding.Config{
		Root:             root,
		PermissionPolicy: policy,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Get tools map
	toolsMap := make(map[string]agent.Tool)
	for _, tool := range tools {
		toolsMap[tool.Spec.Name] = tool
	}

	// 1. Test Write Tool
	writeTool := toolsMap["write"]
	callWrite := core.ToolCall{
		ID:   "call-write-1",
		Name: "write",
		Arguments: core.JSONObject{
			"path":    "test.txt",
			"content": "hello line 1\nhello line 2 modified\n",
		},
	}
	_, err = writeTool.Executor(context.Background(), callWrite)
	if err != nil {
		t.Fatal(err)
	}
	if capturedReq.Action != coding.ActionWrite {
		t.Errorf("expected ActionWrite, got %s", capturedReq.Action)
	}
	if capturedReq.PreviewKind != coding.PreviewDiff {
		t.Errorf("expected PreviewDiff, got %s", capturedReq.PreviewKind)
	}
	if capturedReq.ToolName != "write" || capturedReq.ToolCallID != "call-write-1" {
		t.Errorf("unexpected ToolName/ToolCallID: %s, %s", capturedReq.ToolName, capturedReq.ToolCallID)
	}

	// Test write tool for new file (should use PreviewText)
	callWriteNew := core.ToolCall{
		ID:   "call-write-2",
		Name: "write",
		Arguments: core.JSONObject{
			"path":    "newfile.txt",
			"content": "brand new contents",
		},
	}
	_, err = writeTool.Executor(context.Background(), callWriteNew)
	if err != nil {
		t.Fatal(err)
	}
	if capturedReq.PreviewKind != coding.PreviewText || capturedReq.Preview != "brand new contents" {
		t.Errorf("expected PreviewText with content, got %s: %q", capturedReq.PreviewKind, capturedReq.Preview)
	}

	// 2. Test Edit Tool
	editTool := toolsMap["edit"]
	callEdit := core.ToolCall{
		ID:   "call-edit-1",
		Name: "edit",
		Arguments: core.JSONObject{
			"path": "test.txt",
			"edits": []any{
				map[string]any{
					"oldText": "hello line 1\n",
					"newText": "hello line 1 edited\n",
				},
			},
		},
	}
	_, err = editTool.Executor(context.Background(), callEdit)
	if err != nil {
		t.Fatal(err)
	}
	if capturedReq.Action != coding.ActionEdit {
		t.Errorf("expected ActionEdit, got %s", capturedReq.Action)
	}
	if capturedReq.PreviewKind != coding.PreviewDiff {
		t.Errorf("expected PreviewDiff, got %s", capturedReq.PreviewKind)
	}
	if capturedReq.ToolName != "edit" || capturedReq.ToolCallID != "call-edit-1" {
		t.Errorf("unexpected ToolName/ToolCallID: %s, %s", capturedReq.ToolName, capturedReq.ToolCallID)
	}

	// 3. Test Bash Tool
	bashTool := toolsMap["bash"]
	callBash := core.ToolCall{
		ID:   "call-bash-1",
		Name: "bash",
		Arguments: core.JSONObject{
			"command": "echo 'hello world'",
		},
	}
	_, err = bashTool.Executor(context.Background(), callBash)
	if err != nil {
		t.Fatal(err)
	}
	if capturedReq.Action != coding.ActionBash {
		t.Errorf("expected ActionBash, got %s", capturedReq.Action)
	}
	if capturedReq.PreviewKind != coding.PreviewCommand || capturedReq.Preview != "echo 'hello world'" {
		t.Errorf("expected PreviewCommand, got %s: %q", capturedReq.PreviewKind, capturedReq.Preview)
	}
	if capturedReq.ToolName != "bash" || capturedReq.ToolCallID != "call-bash-1" {
		t.Errorf("unexpected ToolName/ToolCallID: %s, %s", capturedReq.ToolName, capturedReq.ToolCallID)
	}
}
