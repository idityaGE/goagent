package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSystemPromptAssemblyIsRootFirst(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(child, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("root rules"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "a", "AGENTS.md"), []byte("near rules"), 0o600); err != nil {
		t.Fatal(err)
	}
	prompt, instructions, err := (SystemPromptBuilder{Base: "base", Root: root, CWD: child}).Build()
	if err != nil {
		t.Fatal(err)
	}
	if len(instructions) != 2 || strings.Index(prompt, "root rules") > strings.Index(prompt, "near rules") {
		t.Fatalf("instructions = %#v\nprompt = %s", instructions, prompt)
	}
	if SystemPromptHash(prompt) == "" {
		t.Fatal("empty prompt hash")
	}
}
