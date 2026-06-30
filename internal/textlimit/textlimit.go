package textlimit

import "unicode/utf8"

type Result struct {
	Content               string `json:"content"`
	Truncated             bool   `json:"truncated"`
	TruncatedBy           string `json:"truncated_by,omitempty"`
	TotalLines            int    `json:"total_lines"`
	TotalBytes            int    `json:"total_bytes"`
	OutputLines           int    `json:"output_lines"`
	OutputBytes           int    `json:"output_bytes"`
	LastLinePartial       bool   `json:"last_line_partial"`
	FirstLineExceedsLimit bool   `json:"first_line_exceeds_limit"`
	MaxLines              int    `json:"max_lines"`
	MaxBytes              int    `json:"max_bytes"`
}

func Head(content string, maxLines, maxBytes int) Result {
	lines := split(content)
	totalBytes := len([]byte(content))
	if len(lines) <= maxLines && totalBytes <= maxBytes {
		return result(content, false, "", lines, len(lines), totalBytes, maxLines, maxBytes)
	}
	if len(lines) > 0 && len([]byte(lines[0])) > maxBytes {
		r := result("", true, "bytes", lines, 0, 0, maxLines, maxBytes)
		r.FirstLineExceedsLimit = true
		return r
	}
	out := make([]string, 0, min(maxLines, len(lines)))
	bytes := 0
	truncatedBy := "lines"
	for i, line := range lines {
		if i >= maxLines {
			truncatedBy = "lines"
			break
		}
		lineBytes := len([]byte(line))
		if len(out) > 0 {
			lineBytes++
		}
		if bytes+lineBytes > maxBytes {
			truncatedBy = "bytes"
			break
		}
		out = append(out, line)
		bytes += lineBytes
	}
	return result(join(out), true, truncatedBy, lines, len(out), bytes, maxLines, maxBytes)
}

func Tail(content string, maxLines, maxBytes int) Result {
	lines := split(content)
	totalBytes := len([]byte(content))
	if len(lines) <= maxLines && totalBytes <= maxBytes {
		return result(content, false, "", lines, len(lines), totalBytes, maxLines, maxBytes)
	}
	out := make([]string, 0, min(maxLines, len(lines)))
	bytes := 0
	truncatedBy := "lines"
	lastPartial := false
	for i := len(lines) - 1; i >= 0; i-- {
		if len(out) >= maxLines {
			truncatedBy = "lines"
			break
		}
		lineBytes := len([]byte(lines[i]))
		if len(out) > 0 {
			lineBytes++
		}
		if bytes+lineBytes > maxBytes {
			truncatedBy = "bytes"
			if len(out) == 0 {
				clipped := clipEnd(lines[i], maxBytes)
				out = append(out, clipped)
				bytes = len([]byte(clipped))
				lastPartial = true
			}
			break
		}
		out = append(out, lines[i])
		bytes += lineBytes
	}
	reverse(out)
	r := result(join(out), true, truncatedBy, lines, len(out), bytes, maxLines, maxBytes)
	r.LastLinePartial = lastPartial
	return r
}

func split(content string) []string {
	if content == "" {
		return nil
	}
	lines := splitNoRegexp(content)
	if content[len(content)-1] == '\n' {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func splitNoRegexp(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

func join(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	size := 0
	for _, line := range lines {
		size += len(line)
	}
	size += len(lines) - 1
	buf := make([]byte, 0, size)
	for i, line := range lines {
		if i > 0 {
			buf = append(buf, '\n')
		}
		buf = append(buf, line...)
	}
	return string(buf)
}

func result(content string, truncated bool, by string, lines []string, outputLines, outputBytes, maxLines, maxBytes int) Result {
	return Result{
		Content:     content,
		Truncated:   truncated,
		TruncatedBy: by,
		TotalLines:  len(lines),
		TotalBytes:  len([]byte(join(lines))),
		OutputLines: outputLines,
		OutputBytes: outputBytes,
		MaxLines:    maxLines,
		MaxBytes:    maxBytes,
	}
}

func clipEnd(s string, maxBytes int) string {
	if len([]byte(s)) <= maxBytes {
		return s
	}
	start := len(s) - maxBytes
	for start < len(s) && !utf8.RuneStart(s[start]) {
		start++
	}
	return s[start:]
}

func reverse(items []string) {
	for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
		items[i], items[j] = items[j], items[i]
	}
}
