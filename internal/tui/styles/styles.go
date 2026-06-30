package styles

import (
	"charm.land/lipgloss/v2"
)

var (
	HeaderStyle = lipgloss.NewStyle().
		Background(lipgloss.Color("236")).
		Foreground(lipgloss.Color("253")).
		Padding(0, 1).
		Bold(true)

	StatusActive = lipgloss.NewStyle().Foreground(lipgloss.Color("83"))
	StatusIdle   = lipgloss.NewStyle().Foreground(lipgloss.Color("244"))

	InputActiveBorder = lipgloss.Color("75")
	InputIdleBorder   = lipgloss.Color("240")

	HelpStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("242"))

	ModalStyle = lipgloss.NewStyle().
		Border(lipgloss.DoubleBorder()).
		BorderForeground(lipgloss.Color("75")).
		Padding(1, 2).
		Background(lipgloss.Color("235"))
)
