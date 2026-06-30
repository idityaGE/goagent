package diffview

import (
	"regexp"
	"strconv"
	"strings"
)

type DiffLineKind int

const (
	LineEqual DiffLineKind = iota
	LineDelete
	LineInsert
	LineHeader
)

type DiffLine struct {
	Kind    DiffLineKind
	Text    string
	LineNoA int // Line number in file A (0 if not applicable)
	LineNoB int // Line number in file B (0 if not applicable)
}

type DiffHunk struct {
	Header string
	Lines  []DiffLine
}

type ParsedDiff struct {
	FileA string
	FileB string
	Hunks []DiffHunk
}

var hunkHeaderRegexp = regexp.MustCompile(`^@@\s+-(\d+)(?:,\d+)?\s+\+(\d+)(?:,\d+)?\s+@@`)

func ParseUnifiedDiff(diffStr string) ParsedDiff {
	lines := strings.Split(diffStr, "\n")
	var diff ParsedDiff
	var currentHunk *DiffHunk

	var lineNoA, lineNoB int

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if line == "" && i == len(lines)-1 {
			// Skip trailing empty line from split
			continue
		}

		if strings.HasPrefix(line, "--- ") {
			diff.FileA = strings.TrimSpace(strings.TrimPrefix(line, "--- "))
			continue
		}
		if strings.HasPrefix(line, "+++ ") {
			diff.FileB = strings.TrimSpace(strings.TrimPrefix(line, "+++ "))
			continue
		}

		if match := hunkHeaderRegexp.FindStringSubmatch(line); match != nil {
			if currentHunk != nil {
				diff.Hunks = append(diff.Hunks, *currentHunk)
			}
			startA, _ := strconv.Atoi(match[1])
			startB, _ := strconv.Atoi(match[2])
			lineNoA = startA
			lineNoB = startB

			currentHunk = &DiffHunk{
				Header: line,
			}
			continue
		}

		if currentHunk != nil {
			if strings.HasPrefix(line, "-") {
				currentHunk.Lines = append(currentHunk.Lines, DiffLine{
					Kind:    LineDelete,
					Text:    line[1:],
					LineNoA: lineNoA,
				})
				lineNoA++
			} else if strings.HasPrefix(line, "+") {
				currentHunk.Lines = append(currentHunk.Lines, DiffLine{
					Kind:    LineInsert,
					Text:    line[1:],
					LineNoB: lineNoB,
				})
				lineNoB++
			} else if strings.HasPrefix(line, " ") || line == "" {
				text := line
				if len(line) > 0 {
					text = line[1:]
				}
				currentHunk.Lines = append(currentHunk.Lines, DiffLine{
					Kind:    LineEqual,
					Text:    text,
					LineNoA: lineNoA,
					LineNoB: lineNoB,
				})
				lineNoA++
				lineNoB++
			} else if strings.HasPrefix(line, "\\") {
				// E.g., "\ No newline at end of file"
				currentHunk.Lines = append(currentHunk.Lines, DiffLine{
					Kind: LineHeader,
					Text: line,
				})
			}
		}
	}

	if currentHunk != nil {
		diff.Hunks = append(diff.Hunks, *currentHunk)
	}

	return diff
}
