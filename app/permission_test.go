package app

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/idityage/goagent/coding"
	"github.com/idityage/goagent/session"
)

func TestRecordingPermissionPolicyPersistsAllowAndDeny(t *testing.T) {
	store := session.NewStore(filepath.Join(t.TempDir(), "session.jsonl"))
	policy := RecordingPermissionPolicy{
		Store: store,
		Policy: coding.PermissionFunc(func(_ context.Context, request coding.PermissionRequest) error {
			if request.Action == coding.ActionBash {
				return errors.New("no shell")
			}
			return nil
		}),
	}
	if err := policy.Allow(context.Background(), coding.PermissionRequest{Action: coding.ActionWrite, Path: "a"}); err != nil {
		t.Fatal(err)
	}
	if err := policy.Allow(context.Background(), coding.PermissionRequest{Action: coding.ActionBash, Command: "false"}); err == nil {
		t.Fatal("expected denial")
	}
	if err := policy.Allow(context.Background(), coding.PermissionRequest{Action: coding.ActionRead, Path: "a"}); err != nil {
		t.Fatal(err)
	}
	entries, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || !entries[0].Permission.Allowed || entries[1].Permission.Allowed {
		t.Fatalf("entries = %#v", entries)
	}
}
