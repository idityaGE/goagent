package diffview

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/aymanbagabas/go-udiff"
	"github.com/charmbracelet/x/ansi"
	"charm.land/lipgloss/v2"
)

type Options struct {
	Width        int
	Height       int
	Split        bool
	ContextLines int
	ShowLineNums bool
	Language     string
	ScrollX      int
}

var (
	styleHeader = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("36")) // Cyan-ish
	styleHunk   = lipgloss.NewStyle().Foreground(lipgloss.Color("242"))          // Dark grey
	styleLineNum = lipgloss.NewStyle().Foreground(lipgloss.Color("239"))         // Dim grey

	// Premium dark mode friendly colors
	styleDelete = lipgloss.NewStyle().Foreground(lipgloss.Color("203")).Background(lipgloss.Color("52")) // soft red
	styleInsert = lipgloss.NewStyle().Foreground(lipgloss.Color("83")).Background(lipgloss.Color("22"))   // soft green
)

func RenderUnified(diffStr string, opts Options) string {
	diff := ParseUnifiedDiff(diffStr)
	return renderDiff(diff, opts)
}

func RenderBeforeAfter(before, after string, opts Options) string {
	edits := udiff.Strings(before, after)
	ctxLines := opts.ContextLines
	if ctxLines <= 0 {
		ctxLines = 3
	}
	diffStr, err := udiff.ToUnified("old", "new", before, edits, ctxLines)
	if err != nil {
		return ""
	}
	return RenderUnified(diffStr, opts)
}

func highlight(text string, lang string) []string {
	lexer := lexers.Get(lang)
	if lexer == nil {
		lexer = lexers.Fallback
	}
	style := styles.Get("github")
	if style == nil {
		style = styles.Fallback
	}
	formatter := formatters.Get("terminal256")
	if formatter == nil {
		formatter = formatters.Fallback
	}

	iterator, err := lexer.Tokenise(nil, text)
	if err != nil {
		return strings.Split(text, "\n")
	}
	var buf bytes.Buffer
	err = formatter.Format(&buf, style, iterator)
	if err != nil {
		return strings.Split(text, "\n")
	}
	// We want to remove any trailing newline that Split will turn into an extra empty line
	out := buf.String()
	out = strings.TrimSuffix(out, "\n")
	return strings.Split(out, "\n")
}

func renderDiff(diff ParsedDiff, opts Options) string {
	var linesA []string
	var linesB []string
	for _, hunk := range diff.Hunks {
		for _, line := range hunk.Lines {
			if line.Kind == LineEqual || line.Kind == LineDelete {
				linesA = append(linesA, line.Text)
			}
			if line.Kind == LineEqual || line.Kind == LineInsert {
				linesB = append(linesB, line.Text)
			}
		}
	}

	var highlightedA []string
	var highlightedB []string
	if opts.Language != "" {
		highlightedA = highlight(strings.Join(linesA, "\n"), opts.Language)
		highlightedB = highlight(strings.Join(linesB, "\n"), opts.Language)
	}

	getLineA := func(idx int, fallback string) string {
		if idx >= 0 && idx < len(highlightedA) {
			return highlightedA[idx]
		}
		return fallback
	}
	getLineB := func(idx int, fallback string) string {
		if idx >= 0 && idx < len(highlightedB) {
			return highlightedB[idx]
		}
		return fallback
	}

	// Calculate line number widths
	maxLine := 1
	for _, hunk := range diff.Hunks {
		for _, line := range hunk.Lines {
			if line.LineNoA > maxLine {
				maxLine = line.LineNoA
			}
			if line.LineNoB > maxLine {
				maxLine = line.LineNoB
			}
		}
	}
	lineNumWidth := len(strconv.Itoa(maxLine))
	if lineNumWidth < 3 {
		lineNumWidth = 3
	}

	if opts.Split && opts.Width >= 140 {
		return renderSplitDiff(diff, opts, getLineA, getLineB, lineNumWidth)
	}

	// Render Unified
	var result strings.Builder
	if diff.FileA != "" {
		result.WriteString(styleHeader.Render("--- "+diff.FileA) + "\n")
	}
	if diff.FileB != "" {
		result.WriteString(styleHeader.Render("+++ "+diff.FileB) + "\n")
	}

	idxA, idxB := 0, 0
	for _, hunk := range diff.Hunks {
		result.WriteString(styleHunk.Render(hunk.Header) + "\n")
		for _, line := range hunk.Lines {
			var text string
			var prefix string
			var lineStyle lipgloss.Style

			switch line.Kind {
			case LineEqual:
				text = getLineA(idxA, line.Text)
				idxA++
				idxB++
				prefix = " "
			case LineDelete:
				text = getLineA(idxA, line.Text)
				idxA++
				prefix = "-"
				lineStyle = styleDelete
			case LineInsert:
				text = getLineB(idxB, line.Text)
				idxB++
				prefix = "+"
				lineStyle = styleInsert
			case LineHeader:
				result.WriteString(styleHunk.Render(line.Text) + "\n")
				continue
			}

			var lnA, lnB string
			if opts.ShowLineNums {
				if line.Kind == LineEqual {
					lnA = fmt.Sprintf("%*d", lineNumWidth, line.LineNoA)
					lnB = fmt.Sprintf("%*d", lineNumWidth, line.LineNoB)
				} else if line.Kind == LineDelete {
					lnA = fmt.Sprintf("%*d", lineNumWidth, line.LineNoA)
					lnB = strings.Repeat(" ", lineNumWidth)
				} else if line.Kind == LineInsert {
					lnA = strings.Repeat(" ", lineNumWidth)
					lnB = fmt.Sprintf("%*d", lineNumWidth, line.LineNoB)
				}
			}

			var linePrefix string
			if opts.ShowLineNums {
				linePrefix = styleLineNum.Render(lnA+" │ "+lnB+" │") + " "
			}

			fullLineText := prefix + text
			// Horizontal scroll and truncation for unified view as well if Width is set
			if opts.Width > 0 {
				availWidth := opts.Width
				if opts.ShowLineNums {
					availWidth -= (lineNumWidth*2 + 6) // length of prefix
				}
				if availWidth > 0 {
					fullLineText = ansi.TruncateLeft(fullLineText, opts.ScrollX, "")
					fullLineText = ansi.Truncate(fullLineText, availWidth, "")
				}
			}

			if lineStyle.GetForeground() != nil || lineStyle.GetBackground() != nil {
				styledText := lineStyle.Render(fullLineText)
				// Make the background style fill the line to the target width if possible
				if opts.Width > 0 {
					availWidth := opts.Width
					if opts.ShowLineNums {
						availWidth -= (lineNumWidth*2 + 6)
					}
					if availWidth > 0 {
						w := ansi.StringWidth(fullLineText)
						if w < availWidth {
							styledText += lineStyle.Render(strings.Repeat(" ", availWidth-w))
						}
					}
				}
				result.WriteString(linePrefix + styledText + "\n")
			} else {
				result.WriteString(linePrefix + fullLineText + "\n")
			}
		}
	}
	return result.String()
}

type alignedPair struct {
	leftKind  DiffLineKind
	leftText  string
	leftNo    int
	rightKind DiffLineKind
	rightText string
	rightNo   int
}

func renderSplitDiff(diff ParsedDiff, opts Options, getLineA, getLineB func(int, string) string, lineNumWidth int) string {
	var result strings.Builder
	if diff.FileA != "" || diff.FileB != "" {
		result.WriteString(styleHeader.Render(fmt.Sprintf("Split Diff: %s ─── %s", diff.FileA, diff.FileB)) + "\n")
	}

	gutterWidth := 0
	if opts.ShowLineNums {
		gutterWidth = lineNumWidth + 3 // "[lineNo] │ "
	}
	middleSepWidth := 3 // " │ "
	totalDecorations := gutterWidth*2 + middleSepWidth
	colWidth := (opts.Width - totalDecorations) / 2
	if colWidth < 10 {
		colWidth = 10
	}

	type pendingLine struct {
		text string
		no   int
	}

	var aligned []alignedPair
	var pendingDeletes []pendingLine
	var pendingInserts []pendingLine

	flush := func() []alignedPair {
		var pairs []alignedPair
		maxLen := len(pendingDeletes)
		if len(pendingInserts) > maxLen {
			maxLen = len(pendingInserts)
		}
		for idx := 0; idx < maxLen; idx++ {
			var p alignedPair
			if idx < len(pendingDeletes) {
				dl := pendingDeletes[idx]
				p.leftKind = LineDelete
				p.leftText = dl.text
				p.leftNo = dl.no
			}
			if idx < len(pendingInserts) {
				il := pendingInserts[idx]
				p.rightKind = LineInsert
				p.rightText = il.text
				p.rightNo = il.no
			}
			pairs = append(pairs, p)
		}
		pendingDeletes = nil
		pendingInserts = nil
		return pairs
	}

	idxA, idxB := 0, 0
	for _, hunk := range diff.Hunks {
		for _, line := range hunk.Lines {
			switch line.Kind {
			case LineEqual:
				tA := getLineA(idxA, line.Text)
				tB := getLineB(idxB, line.Text)
				idxA++
				idxB++
				aligned = append(aligned, flush()...)
				aligned = append(aligned, alignedPair{
					leftKind: LineEqual, leftText: tA, leftNo: line.LineNoA,
					rightKind: LineEqual, rightText: tB, rightNo: line.LineNoB,
				})
			case LineDelete:
				tA := getLineA(idxA, line.Text)
				idxA++
				pendingDeletes = append(pendingDeletes, pendingLine{text: tA, no: line.LineNoA})
			case LineInsert:
				tB := getLineB(idxB, line.Text)
				idxB++
				pendingInserts = append(pendingInserts, pendingLine{text: tB, no: line.LineNoB})
			case LineHeader:
				aligned = append(aligned, flush()...)
				aligned = append(aligned, alignedPair{leftKind: LineHeader, leftText: line.Text})
			}
		}
		aligned = append(aligned, flush()...)
	}

	midSep := styleLineNum.Render(" │ ")

	for _, pair := range aligned {
		if pair.leftKind == LineHeader {
			result.WriteString(styleHunk.Render(pair.leftText) + "\n")
			continue
		}

		// Left Gutter
		var leftGutter string
		if opts.ShowLineNums {
			lnA := ""
			if pair.leftNo > 0 {
				lnA = fmt.Sprintf("%*d", lineNumWidth, pair.leftNo)
			} else {
				lnA = strings.Repeat(" ", lineNumWidth)
			}
			leftGutter = styleLineNum.Render(lnA+" │") + " "
		}

		// Left Content
		var leftFormatted string
		if pair.leftKind == LineDelete {
			full := "-" + pair.leftText
			full = ansi.TruncateLeft(full, opts.ScrollX, "")
			full = ansi.Truncate(full, colWidth, "")
			w := ansi.StringWidth(full)
			leftFormatted = styleDelete.Render(full)
			if w < colWidth {
				leftFormatted += styleDelete.Render(strings.Repeat(" ", colWidth-w))
			}
		} else if pair.leftKind == LineEqual {
			full := " " + pair.leftText
			full = ansi.TruncateLeft(full, opts.ScrollX, "")
			full = ansi.Truncate(full, colWidth, "")
			w := ansi.StringWidth(full)
			leftFormatted = full
			if w < colWidth {
				leftFormatted += strings.Repeat(" ", colWidth-w)
			}
		} else {
			leftFormatted = strings.Repeat(" ", colWidth)
		}

		// Right Gutter
		var rightGutter string
		if opts.ShowLineNums {
			lnB := ""
			if pair.rightNo > 0 {
				lnB = fmt.Sprintf("%*d", lineNumWidth, pair.rightNo)
			} else {
				lnB = strings.Repeat(" ", lineNumWidth)
			}
			rightGutter = styleLineNum.Render(lnB+" │") + " "
		}

		// Right Content
		var rightFormatted string
		if pair.rightKind == LineInsert {
			full := "+" + pair.rightText
			full = ansi.TruncateLeft(full, opts.ScrollX, "")
			full = ansi.Truncate(full, colWidth, "")
			w := ansi.StringWidth(full)
			rightFormatted = styleInsert.Render(full)
			if w < colWidth {
				rightFormatted += styleInsert.Render(strings.Repeat(" ", colWidth-w))
			}
		} else if pair.rightKind == LineEqual {
			full := " " + pair.rightText
			full = ansi.TruncateLeft(full, opts.ScrollX, "")
			full = ansi.Truncate(full, colWidth, "")
			w := ansi.StringWidth(full)
			rightFormatted = full
			if w < colWidth {
				rightFormatted += strings.Repeat(" ", colWidth-w)
			}
		} else {
			rightFormatted = strings.Repeat(" ", colWidth)
		}

		result.WriteString(leftGutter + leftFormatted + midSep + rightGutter + rightFormatted + "\n")
	}

	return result.String()
}
