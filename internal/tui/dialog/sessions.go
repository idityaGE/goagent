package dialog

import (
	"fmt"
	"strings"

	"github.com/idityage/goagent/app"
	"github.com/idityage/goagent/internal/tui/styles"
	"charm.land/lipgloss/v2"
)

type SessionPickerState struct {
	Sessions []app.SessionInfo
	Cursor   int
	Active   bool
}

func NewSessionPickerState() *SessionPickerState {
	return &SessionPickerState{
		Sessions: nil,
		Cursor:   0,
		Active:   false,
	}
}

func (s *SessionPickerState) Render(width, height int) string {
	var sb strings.Builder
	sb.WriteString(lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("75")).Render("📁 Select Session") + "\n\n")

	if len(s.Sessions) == 0 {
		sb.WriteString("No sessions found.\n")
	} else {
		for i, sess := range s.Sessions {
			cursor := "  "
			styleLine := lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
			if i == s.Cursor {
				cursor = "> "
				styleLine = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("75"))
			}

			title := sess.Title
			if title == "" {
				title = sess.ID
			}
			sb.WriteString(cursor + styleLine.Render(title))
			sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("244")).Render(fmt.Sprintf(" (%s - %s)", sess.Provider, sess.Model)))
			sb.WriteString("\n")
		}
	}
	sb.WriteString("\n" + lipgloss.NewStyle().Foreground(lipgloss.Color("243")).Render("[↑/↓] Navigate   [enter] Select   [n] New Session   [esc] Cancel") + "\n")

	return styles.ModalStyle.Render(sb.String())
}
