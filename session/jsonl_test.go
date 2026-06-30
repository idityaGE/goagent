package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/idityage/goagent/core"
)

func TestStoreAppendLoadAndReplayMessages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions", "one.jsonl")
	store := NewStore(path)
	entries := []Entry{
		NewSessionInfo("session-1", core.JSONObject{"cwd": "/tmp/work"}),
		NewModelChange("openai", "gpt-5.5"),
		NewMessage(core.NewUserMessage("hello")),
		NewMessage(core.NewAssistantMessage("hi", []core.ToolCall{{ID: "call-1", Name: "read", Arguments: core.JSONObject{"path": "README.md"}}})),
	}
	if err := store.AppendMany(entries); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded) != len(entries) {
		t.Fatalf("loaded %d entries, want %d", len(loaded), len(entries))
	}
	messages := ReplayMessages(loaded)
	if len(messages) != 2 || messages[0].Content != "hello" || messages[1].ToolCalls[0].Name != "read" {
		t.Fatalf("messages = %#v", messages)
	}
}

func TestStoreLoadMissingFile(t *testing.T) {
	entries, err := NewStore(filepath.Join(t.TempDir(), "missing.jsonl")).Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("entries = %#v", entries)
	}
}

func TestStoreRejectsInvalidEntry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.jsonl")
	if err := os.WriteFile(path, []byte(`{"type":"message"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := NewStore(path).Load()
	if err == nil {
		t.Fatal("expected invalid entry error")
	}
}

func TestStorePartialLastLineRequiresExplicitRecovery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "partial.jsonl")
	valid, err := NewMessage(core.NewUserMessage("saved")).MarshalJSONLine()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(append(valid, '\n'), []byte(`{"type":"message"`)...), 0o600); err != nil {
		t.Fatal(err)
	}
	store := NewStore(path)
	if _, err := store.Load(); err == nil || !strings.Contains(err.Error(), path+":2") {
		t.Fatalf("strict load error = %v", err)
	}
	entries, err := store.LoadWithOptions(LoadOptions{RecoverPartialLastLine: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Message.Content != "saved" {
		t.Fatalf("entries = %#v", entries)
	}
}

func TestReplayIncludesSummariesButNotAuditEntries(t *testing.T) {
	entries := []Entry{
		NewMessage(core.NewUserMessage("before")),
		NewToolStart(core.ToolCall{ID: "call", Name: "read"}),
		NewPermissionDecision("write", "a.txt", "", false, "denied"),
		NewSummary(core.NewAssistantMessage("summary", nil), nil),
	}
	messages := ReplayMessages(entries)
	if len(messages) != 2 || messages[0].Content != "before" || messages[1].Content != "summary" {
		t.Fatalf("messages = %#v", messages)
	}
}

func TestIndexCreateListAndLoad(t *testing.T) {
	index := NewIndex(filepath.Join(t.TempDir(), "sessions", "index.json"))
	now := time.Now().UTC()
	if err := index.Create(Record{ID: "one", Path: "/sessions/one.jsonl", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := index.Create(Record{ID: "two", Path: "/sessions/two.jsonl", CreatedAt: now, UpdatedAt: now.Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	records, err := index.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 || records[0].ID != "two" {
		t.Fatalf("records = %#v", records)
	}
	record, ok, err := index.Load("one")
	if err != nil || !ok || record.Path != "/sessions/one.jsonl" {
		t.Fatalf("record = %#v, ok = %v, err = %v", record, ok, err)
	}
}
