package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const defaultSystemPrompt = "You are a coding agent. Work carefully inside the configured workspace, inspect relevant files before editing, and report verification results."

type ProjectInstruction struct {
	Path    string
	Content string
}

type SystemPromptBuilder struct {
	Base string
	Root string
	CWD  string
}

func (b SystemPromptBuilder) Build() (string, []ProjectInstruction, error) {
	base := strings.TrimSpace(b.Base)
	if base == "" {
		base = defaultSystemPrompt
	}
	instructions, err := DiscoverProjectInstructions(b.Root, b.CWD)
	if err != nil {
		return "", nil, err
	}
	parts := []string{base}
	if b.Root != "" {
		parts = append(parts, "Workspace root: "+b.Root)
	}
	for _, instruction := range instructions {
		parts = append(parts, fmt.Sprintf("Project instructions from %s:\n%s", instruction.Path, strings.TrimSpace(instruction.Content)))
	}
	return strings.Join(parts, "\n\n"), instructions, nil
}

// DiscoverProjectInstructions reads AGENTS.md files from the workspace root
// toward cwd. Later (nearer) files therefore have deterministic precedence.
func DiscoverProjectInstructions(root, cwd string) ([]ProjectInstruction, error) {
	if root == "" {
		return nil, nil
	}
	root = filepath.Clean(root)
	if cwd == "" {
		cwd = root
	}
	cwd = filepath.Clean(cwd)
	rel, err := filepath.Rel(root, cwd)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		cwd = root
		rel = "."
	}
	directories := []string{root}
	if rel != "." {
		current := root
		for _, component := range strings.Split(rel, string(filepath.Separator)) {
			current = filepath.Join(current, component)
			directories = append(directories, current)
		}
	}
	result := make([]ProjectInstruction, 0, len(directories))
	for _, directory := range directories {
		path := filepath.Join(directory, "AGENTS.md")
		data, readErr := os.ReadFile(path)
		if os.IsNotExist(readErr) {
			continue
		}
		if readErr != nil {
			return nil, readErr
		}
		result = append(result, ProjectInstruction{Path: path, Content: string(data)})
	}
	return result, nil
}

func SystemPromptHash(prompt string) string {
	sum := sha256.Sum256([]byte(prompt))
	return hex.EncodeToString(sum[:])
}
