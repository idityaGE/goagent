package chat

import (
	"fmt"

	"charm.land/lipgloss/v2"
)

type ItemKind string

const (
	ItemUser      ItemKind = "user"
	ItemAssistant ItemKind = "assistant"
	ItemThinking  ItemKind = "thinking"
	ItemTool      ItemKind = "tool"
	ItemError     ItemKind = "error"
)

type Item interface {
	Kind() ItemKind
	Render(width int) string
}

type UserItem struct {
	Text string
}

func (u *UserItem) Kind() ItemKind { return ItemUser }
func (u *UserItem) Render(width int) string {
	return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("39")).Render("👤 User:") + "\n" + u.Text + "\n"
}

type AssistantItem struct {
	Text string
}

func (a *AssistantItem) Kind() ItemKind { return ItemAssistant }
func (a *AssistantItem) Render(width int) string {
	prefix := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("75")).Render("🤖 Assistant:") + "\n"
	r := NewMarkdownRenderer(width)
	return prefix + r.Render(a.Text) + "\n"
}

type ThinkingItem struct {
	Text      string
	Collapsed bool
}

func (t *ThinkingItem) Kind() ItemKind { return ItemThinking }
func (t *ThinkingItem) Render(width int) string {
	prefix := lipgloss.NewStyle().Italic(true).Foreground(lipgloss.Color("244")).Render("💭 Thinking...")
	if t.Collapsed {
		return prefix + " (collapsed)\n"
	}
	styleContent := lipgloss.NewStyle().Foreground(lipgloss.Color("242"))
	return prefix + "\n" + styleContent.Render(t.Text) + "\n"
}

type ToolItem struct {
	ID        string
	Name      string
	Command   string
	Running   bool
	Finished  bool
	Success   bool
	Result    string
	Collapsed bool
}

func (t *ToolItem) Kind() ItemKind { return ItemTool }
func (t *ToolItem) Render(width int) string {
	var status string
	if t.Running {
		status = lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Render("running...")
	} else if t.Finished {
		if t.Success {
			status = lipgloss.NewStyle().Foreground(lipgloss.Color("83")).Render("success")
		} else {
			status = lipgloss.NewStyle().Foreground(lipgloss.Color("203")).Render("failed")
		}
	} else {
		status = "queued"
	}

	header := fmt.Sprintf("🛠️  Tool: %s (%s)", lipgloss.NewStyle().Bold(true).Render(t.Name), status)

	styleCard := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("240")).
		Padding(0, 1)

	if t.Collapsed {
		return styleCard.Render(header+" (collapsed)") + "\n"
	}

	content := header
	if t.Command != "" {
		content += "\n" + lipgloss.NewStyle().Foreground(lipgloss.Color("245")).Render("Cmd: "+t.Command)
	}
	if t.Result != "" {
		res := t.Result
		if len(res) > 300 {
			res = res[:300] + "..."
		}
		content += "\n" + lipgloss.NewStyle().Foreground(lipgloss.Color("242")).Render(res)
	}

	return styleCard.Render(content) + "\n"
}

type ErrorItem struct {
	Text string
}

func (e *ErrorItem) Kind() ItemKind { return ItemError }
func (e *ErrorItem) Render(width int) string {
	styleErr := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("9"))
	return styleErr.Render("❌ Error:") + "\n" + e.Text + "\n"
}
