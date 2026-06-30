package coding

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/idityage/goagent/core"
)

func TestNewToolsAndPathContainment(t *testing.T) {
	root := t.TempDir()
	tools, err := NewTools(Config{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	if got := []string{tools[0].Spec.Name, tools[1].Spec.Name, tools[2].Spec.Name, tools[3].Spec.Name}; strings.Join(got, ",") != "read,write,edit,bash" {
		t.Fatalf("tools = %#v", got)
	}
	_, err = tools[0].Executor(context.Background(), core.ToolCall{
		ID:        "read",
		Name:      "read",
		Arguments: core.JSONObject{"path": "../outside.txt"},
	})
	if err == nil {
		t.Fatal("expected containment error")
	}
}

func TestReadWriteEditTools(t *testing.T) {
	root := t.TempDir()
	tools, err := NewTools(Config{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	write := tools[1]
	edit := tools[2]
	read := tools[0]
	if _, err := write.Executor(context.Background(), core.ToolCall{
		ID:        "write",
		Name:      "write",
		Arguments: core.JSONObject{"path": "dir/file.txt", "content": "alpha\r\nbeta\r\n"},
	}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "dir", "file.txt")
	if _, err := edit.Executor(context.Background(), core.ToolCall{
		ID:   "edit",
		Name: "edit",
		Arguments: core.JSONObject{"path": "dir/file.txt", "edits": []any{
			map[string]any{"oldText": "alpha", "newText": "one"},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "one\r\nbeta\r\n" {
		t.Fatalf("content = %q", string(data))
	}
	result, err := read.Executor(context.Background(), core.ToolCall{
		ID:        "read",
		Name:      "read",
		Arguments: core.JSONObject{"path": "dir/file.txt", "offset": 2, "limit": 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(result.Content, "beta") {
		t.Fatalf("read content = %q", result.Content)
	}
}

func TestEditRollsBackOnFailure(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "file.txt")
	if err := os.WriteFile(path, []byte("alpha\nbeta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tools, err := NewTools(Config{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	_, err = tools[2].Executor(context.Background(), core.ToolCall{
		ID:   "edit",
		Name: "edit",
		Arguments: core.JSONObject{"path": "file.txt", "edits": []any{
			map[string]any{"oldText": "alpha", "newText": "one"},
			map[string]any{"oldText": "missing", "newText": "two"},
		}},
	})
	if err == nil {
		t.Fatal("expected edit failure")
	}
	data, _ := os.ReadFile(path)
	if string(data) != "alpha\nbeta\n" {
		t.Fatalf("edit did not roll back: %q", string(data))
	}
}

func TestBashToolCapturesOutputAndPermission(t *testing.T) {
	root := t.TempDir()
	var sawBash bool
	tools, err := NewTools(Config{
		Root: root,
		PermissionPolicy: PermissionFunc(func(ctx context.Context, req PermissionRequest) error {
			if req.Action == ActionBash && req.Command == "printf hello" {
				sawBash = true
			}
			return nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := tools[3].Executor(context.Background(), core.ToolCall{
		ID:        "bash",
		Name:      "bash",
		Arguments: core.JSONObject{"command": "printf hello", "timeout": 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.OK || result.Content != "hello" || !sawBash {
		t.Fatalf("result=%#v sawBash=%v", result, sawBash)
	}
}
