package chat

import (
	"strings"
)

func RenderTranscript(items []Item, width int) string {
	var sb strings.Builder
	for _, item := range items {
		sb.WriteString(item.Render(width))
		sb.WriteString("\n")
	}
	return sb.String()
}
