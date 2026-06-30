package chat

import (
	"strings"

	"github.com/idityage/goagent/internal/tui/diffview"
	"charm.land/glamour/v2"
)

type MarkdownRenderer struct {
	width int
	style string
}

func NewMarkdownRenderer(width int) *MarkdownRenderer {
	return &MarkdownRenderer{
		width: width,
		style: "dark",
	}
}

func (r *MarkdownRenderer) Render(markdown string) string {
	if markdown == "" {
		return ""
	}
	width := r.width
	if width <= 0 {
		width = 80
	}

	var result strings.Builder
	pos := 0

	glam, err := glamour.NewTermRenderer(
		glamour.WithStandardStyle(r.style),
		glamour.WithWordWrap(width),
	)
	if err != nil {
		return markdown
	}

	for {
		startIdx := -1

		idxDiff := strings.Index(markdown[pos:], "```diff")
		idxUnified := strings.Index(markdown[pos:], "```unified")
		idxPatch := strings.Index(markdown[pos:], "```patch")

		// Find the earliest index
		if idxDiff != -1 {
			startIdx = idxDiff
		}
		if idxUnified != -1 && (startIdx == -1 || idxUnified < startIdx) {
			startIdx = idxUnified
		}
		if idxPatch != -1 && (startIdx == -1 || idxPatch < startIdx) {
			startIdx = idxPatch
		}

		if startIdx == -1 {
			remaining := markdown[pos:]
			if strings.TrimSpace(remaining) != "" {
				rendered, err := glam.Render(remaining)
				if err == nil {
					result.WriteString(rendered)
				} else {
					result.WriteString(remaining)
				}
			}
			break
		}

		startIdx += pos

		// Render preceding markdown
		preceding := markdown[pos:startIdx]
		if strings.TrimSpace(preceding) != "" {
			rendered, err := glam.Render(preceding)
			if err == nil {
				result.WriteString(rendered)
			} else {
				result.WriteString(preceding)
			}
		}

		// Find the end of line containing ```lang
		contentStart := strings.Index(markdown[startIdx:], "\n")
		if contentStart == -1 {
			result.WriteString(markdown[startIdx:])
			break
		}
		contentStart += startIdx + 1

		endIdx := strings.Index(markdown[contentStart:], "```")
		if endIdx == -1 {
			diffContent := markdown[contentStart:]
			renderedDiff := diffview.RenderUnified(diffContent, diffview.Options{
				Width:        width,
				ShowLineNums: true,
				Split:        width >= 140,
			})
			result.WriteString(renderedDiff)
			break
		}
		endIdx += contentStart

		diffContent := markdown[contentStart:endIdx]
		renderedDiff := diffview.RenderUnified(diffContent, diffview.Options{
			Width:        width,
			ShowLineNums: true,
			Split:        width >= 140,
		})
		result.WriteString(renderedDiff)

		pos = endIdx + 3
	}

	return result.String()
}
