package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/idityage/goagent/coding"
)

type cliPermissionPolicy struct {
	input     *bufio.Reader
	output    io.Writer
	allowAll  bool
	denyTools bool
	mu        sync.Mutex
}

func newCLIPermissionPolicy(input io.Reader, output io.Writer, allowAll, denyTools bool) *cliPermissionPolicy {
	return &cliPermissionPolicy{input: bufio.NewReader(input), output: output, allowAll: allowAll, denyTools: denyTools}
}

func (p *cliPermissionPolicy) Allow(ctx context.Context, request coding.PermissionRequest) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if request.Action == coding.ActionRead || p.allowAll {
		return nil
	}
	if p.denyTools {
		return coding.PermissionDeniedError{Request: request, Reason: "tool denied by --deny-tools"}
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	detail := request.Path
	if request.Action == coding.ActionBash {
		detail = request.Command
	}
	if _, err := fmt.Fprintf(p.output, "Allow %s? %s [y/N]: ", request.Action, detail); err != nil {
		return err
	}
	answer, err := p.input.ReadString('\n')
	if err != nil && err != io.EOF {
		return err
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	if answer == "y" || answer == "yes" {
		return nil
	}
	return coding.PermissionDeniedError{Request: request, Reason: "user denied tool"}
}
