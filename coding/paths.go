package coding

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func resolveContained(root, raw string, parentMustExist bool) (string, error) {
	if raw == "" {
		return "", ToolInputError{Message: "path must not be empty"}
	}
	path := filepath.Clean(raw)
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	target := abs
	if evaluated, err := filepath.EvalSymlinks(abs); err == nil {
		target = evaluated
	} else if !os.IsNotExist(err) {
		return "", err
	} else if parentMustExist {
		return "", err
	} else {
		parent := filepath.Dir(abs)
		evaluatedParent, parentErr := filepath.EvalSymlinks(parent)
		if parentErr == nil {
			target = filepath.Join(evaluatedParent, filepath.Base(abs))
		}
	}
	target = filepath.Clean(target)
	if !inside(root, target) {
		return "", ToolInputError{Message: fmt.Sprintf("path escapes workspace root: %s", raw)}
	}
	return target, nil
}

func inside(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func detectLineEnding(content string) string {
	crlf := strings.Index(content, "\r\n")
	lf := strings.Index(content, "\n")
	if lf == -1 || crlf == -1 {
		return "\n"
	}
	if crlf < lf {
		return "\r\n"
	}
	return "\n"
}

func normalizeLF(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

func restoreLineEndings(text, ending string) string {
	if ending == "\r\n" {
		return strings.ReplaceAll(text, "\n", "\r\n")
	}
	return text
}
