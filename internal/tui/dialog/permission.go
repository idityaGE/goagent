package dialog

import (
	"fmt"
	"strings"

	"github.com/idityage/goagent/coding"
	"github.com/idityage/goagent/internal/tui/diffview"
	"github.com/idityage/goagent/internal/tui/styles"
	"charm.land/bubbles/v2/viewport"
	"charm.land/lipgloss/v2"
)

type PermissionState struct {
	Request  coding.PermissionRequest
	Reply    chan<- string
	Viewport viewport.Model
	Width    int
	Height   int
}

func NewPermissionState(req coding.PermissionRequest, reply chan<- string) *PermissionState {
	return &PermissionState{
		Request: req,
		Reply:   reply,
	}
}

func (p *PermissionState) Render(width, height int) string {
	var sb strings.Builder

	sb.WriteString(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("203")).Render("⚠️  Permission Request") + "\n\n")

	sb.WriteString(fmt.Sprintf("Action:  %s\n", lipgloss.NewStyle().Bold(true).Render(string(p.Request.Action))))
	if p.Request.Path != "" {
		sb.WriteString(fmt.Sprintf("Path:    %s\n", p.Request.Path))
	}
	if p.Request.Command != "" {
		sb.WriteString(fmt.Sprintf("Command: %s\n", p.Request.Command))
	}
	sb.WriteString("\n")

	sb.WriteString(lipgloss.NewStyle().Underline(true).Render("Preview:") + "\n")

	previewWidth := width - 10
	if previewWidth < 40 {
		previewWidth = 40
	}

	switch p.Request.PreviewKind {
	case coding.PreviewDiff:
		diffRendered := diffview.RenderUnified(p.Request.Preview, diffview.Options{
			Width:        previewWidth,
			ShowLineNums: true,
		})
		sb.WriteString(diffRendered)
	case coding.PreviewCommand:
		sb.WriteString(lipgloss.NewStyle().Background(lipgloss.Color("236")).Padding(0, 1).Render(p.Request.Preview) + "\n")
	case coding.PreviewText:
		txt := p.Request.Preview
		if len(txt) > 500 {
			txt = txt[:500] + "\n... (truncated)"
		}
		sb.WriteString(txt + "\n")
	default:
		sb.WriteString("No preview available\n")
	}

	sb.WriteString("\n" + lipgloss.NewStyle().Foreground(lipgloss.Color("243")).Render("[a] Allow Once   [s] Allow for Session   [d/esc] Deny") + "\n")

	return styles.ModalStyle.Render(sb.String())
}
