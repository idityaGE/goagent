package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/idityage/goagent/agent"
	"github.com/idityage/goagent/app"
	"github.com/idityage/goagent/coding"
	"github.com/idityage/goagent/internal/tui/chat"

	tea "charm.land/bubbletea/v2"
)

func TestModelInitAndResize(t *testing.T) {
	policy := NewTUIPermissionPolicy()
	cfg := app.SessionConfig{}
	m := NewModel(nil, cfg, policy)

	if m.running {
		t.Error("model should not be running initially")
	}

	sizeMsg := tea.WindowSizeMsg{Width: 100, Height: 50}
	updatedModel, _ := m.Update(sizeMsg)
	mUpdated := updatedModel.(Model)

	if mUpdated.width != 100 || mUpdated.height != 50 {
		t.Errorf("expected 100x50, got %dx%d", mUpdated.width, mUpdated.height)
	}

	if mUpdated.chatViewport.Width() != 100 {
		t.Errorf("expected viewport width 100, got %d", mUpdated.chatViewport.Width())
	}
}

func TestModelEventHandling(t *testing.T) {
	policy := NewTUIPermissionPolicy()
	cfg := app.SessionConfig{}
	m := NewModel(nil, cfg, policy)

	ev := agent.Event{
		Type:  agent.EventMessageDelta,
		Delta: "hello ",
	}
	updatedModel, _ := m.Update(agentEventMsg{Event: ev})
	m = updatedModel.(Model)

	ev2 := agent.Event{
		Type:  agent.EventMessageDelta,
		Delta: "world",
	}
	updatedModel, _ = m.Update(agentEventMsg{Event: ev2})
	m = updatedModel.(Model)

	if len(m.items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(m.items))
	}

	ai, ok := m.items[0].(*chat.AssistantItem)
	if !ok {
		t.Fatalf("expected AssistantItem, got %T", m.items[0])
	}
	if ai.Text != "hello world" {
		t.Errorf("expected 'hello world', got %s", ai.Text)
	}
}

func TestModelPermissionPrompt(t *testing.T) {
	policy := NewTUIPermissionPolicy()
	cfg := app.SessionConfig{}
	m := NewModel(nil, cfg, policy)

	req := coding.PermissionRequest{
		Action:      coding.ActionWrite,
		Path:        "/path/to/file",
		PreviewKind: coding.PreviewText,
		Preview:     "content",
	}
	reply := make(chan Decision, 1)

	updatedModel, _ := m.Update(permissionRequestMsg{
		Request: req,
		Reply:   reply,
	})
	m = updatedModel.(Model)

	if m.overlay != OverlayPermission || m.permission == nil {
		t.Fatalf("expected OverlayPermission, got %v", m.overlay)
	}

	if m.permission.Request.Path != "/path/to/file" {
		t.Errorf("expected path /path/to/file, got %s", m.permission.Request.Path)
	}

	keyMsg := tea.KeyPressMsg(tea.Key{Text: "a"})
	updatedModel, _ = m.Update(keyMsg)
	m = updatedModel.(Model)

	if m.overlay != OverlayNone {
		t.Errorf("expected overlay to be closed, got %v", m.overlay)
	}

	select {
	case dec := <-reply:
		if dec != DecisionAllowOnce {
			t.Errorf("expected DecisionAllowOnce, got %s", dec)
		}
	default:
		t.Error("expected reply but got none")
	}
}

func TestTUIPermissionPolicyAllow(t *testing.T) {
	policy := NewTUIPermissionPolicy()
	req := coding.PermissionRequest{
		Action: coding.ActionWrite,
		Path:   "/path/to/file",
	}

	// Channel to watch for prompt and reply automatically in background
	go func() {
		select {
		case prompt := <-policy.requests:
			prompt.Reply <- DecisionAllowSession
		}
	}()

	err := policy.Allow(context.Background(), req)
	if err != nil {
		t.Fatalf("Allow failed: %v", err)
	}

	// It should now be cached, allowing subsequent call without prompting
	err2 := policy.Allow(context.Background(), req)
	if err2 != nil {
		t.Fatalf("Cached Allow failed: %v", err2)
	}
}

func TestSlashCommands(t *testing.T) {
	policy := NewTUIPermissionPolicy()
	cfg := app.SessionConfig{}
	m := NewModel(nil, cfg, policy)

	// Test /compact command
	m.items = append(m.items, &chat.ThinkingItem{Text: "thinking step", Collapsed: false})
	m.handleSlashCommand("/compact")
	if len(m.items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(m.items))
	}
	ti := m.items[0].(*chat.ThinkingItem)
	if !ti.Collapsed {
		t.Error("expected thinking item to be collapsed after /compact")
	}

	// Test /permissions command
	m.handleSlashCommand("/permissions")
	// The last item should contain permission status info
	lastItem := m.items[len(m.items)-1].(*chat.AssistantItem)
	if !strings.Contains(lastItem.Text, "Active permission decisions:") {
		t.Errorf("expected permission status, got %s", lastItem.Text)
	}
}
