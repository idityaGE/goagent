package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/idityage/goagent/coding"
)

func TestCLIPermissionPolicyModes(t *testing.T) {
	request := coding.PermissionRequest{Action: coding.ActionWrite, Path: "file.txt"}
	if err := newCLIPermissionPolicy(strings.NewReader(""), &bytes.Buffer{}, true, false).Allow(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	err := newCLIPermissionPolicy(strings.NewReader(""), &bytes.Buffer{}, false, true).Allow(context.Background(), request)
	var denied coding.PermissionDeniedError
	if !errors.As(err, &denied) {
		t.Fatalf("error = %v", err)
	}
	var output bytes.Buffer
	if err := newCLIPermissionPolicy(strings.NewReader("yes\n"), &output, false, false).Allow(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Allow write?") {
		t.Fatalf("prompt = %q", output.String())
	}
}

func TestCLIPermissionPolicyAlwaysAllowsRead(t *testing.T) {
	err := newCLIPermissionPolicy(strings.NewReader(""), &bytes.Buffer{}, false, true).Allow(
		context.Background(), coding.PermissionRequest{Action: coding.ActionRead, Path: "file.txt"},
	)
	if err != nil {
		t.Fatal(err)
	}
}
