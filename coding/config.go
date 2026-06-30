package coding

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/idityage/goagent/core"
)

const (
	DefaultMaxOutputBytes = 50 * 1024
	DefaultMaxOutputLines = 2000
)

type Action string

const (
	ActionRead  Action = "read"
	ActionWrite Action = "write"
	ActionEdit  Action = "edit"
	ActionBash  Action = "bash"
)

type PermissionPreviewKind string

const (
	PreviewNone    PermissionPreviewKind = ""
	PreviewCommand PermissionPreviewKind = "command"
	PreviewText    PermissionPreviewKind = "text"
	PreviewDiff    PermissionPreviewKind = "diff"
)

type PermissionRequest struct {
	Action      Action
	Path        string
	Command     string
	PreviewKind PermissionPreviewKind
	Preview     string
	ToolName    string
	ToolCallID  string
}

type PermissionPolicy interface {
	Allow(ctx context.Context, req PermissionRequest) error
}

type PermissionFunc func(context.Context, PermissionRequest) error

func (f PermissionFunc) Allow(ctx context.Context, req PermissionRequest) error {
	return f(ctx, req)
}

type PermissionDeniedError struct {
	Request PermissionRequest
	Reason  string
}

func (e PermissionDeniedError) Error() string {
	reason := e.Reason
	if reason == "" {
		reason = "permission denied"
	}
	return fmt.Sprintf("%s: %s", reason, e.Request.Action)
}

// DenyMutatingPolicy is the safe headless default. Frontends should provide a
// policy that asks the user or explicitly opts into allow/deny-all behavior.
type DenyMutatingPolicy struct{}

func (DenyMutatingPolicy) Allow(_ context.Context, req PermissionRequest) error {
	if req.Action == ActionRead {
		return nil
	}
	return PermissionDeniedError{Request: req}
}

type Config struct {
	Root               string
	MaxOutputBytes     int
	MaxOutputLines     int
	ShellCommandPrefix string
	TempDir            string
	PermissionPolicy   PermissionPolicy
}

func (c Config) withDefaults() (Config, error) {
	if c.Root == "" {
		wd, err := os.Getwd()
		if err != nil {
			return c, err
		}
		c.Root = wd
	}
	root, err := filepath.Abs(c.Root)
	if err != nil {
		return c, err
	}
	if evaluated, err := filepath.EvalSymlinks(root); err == nil {
		root = evaluated
	}
	c.Root = filepath.Clean(root)
	if c.MaxOutputBytes <= 0 {
		c.MaxOutputBytes = DefaultMaxOutputBytes
	}
	if c.MaxOutputLines <= 0 {
		c.MaxOutputLines = DefaultMaxOutputLines
	}
	if c.TempDir == "" {
		c.TempDir = os.TempDir()
	}
	return c, nil
}

func (c Config) allow(ctx context.Context, req PermissionRequest) error {
	if c.PermissionPolicy == nil {
		return nil
	}
	return c.PermissionPolicy.Allow(ctx, req)
}

type ToolInputError struct {
	Message string
}

func (e ToolInputError) Error() string { return e.Message }

var lockPool sync.Map

func fileLock(path string) *sync.Mutex {
	value, _ := lockPool.LoadOrStore(path, &sync.Mutex{})
	return value.(*sync.Mutex)
}

func stringArg(args core.JSONObject, name string) (string, error) {
	value, ok := args[name]
	if !ok {
		return "", ToolInputError{Message: fmt.Sprintf("%s must be a string", name)}
	}
	text, ok := value.(string)
	if !ok {
		return "", ToolInputError{Message: fmt.Sprintf("%s must be a string", name)}
	}
	return text, nil
}

func optionalIntArg(args core.JSONObject, name string) (int, bool, error) {
	value, ok := args[name]
	if !ok || value == nil {
		return 0, false, nil
	}
	switch v := value.(type) {
	case int:
		return v, true, nil
	case int64:
		return int(v), true, nil
	case float64:
		if v != float64(int(v)) {
			return 0, false, ToolInputError{Message: fmt.Sprintf("%s must be an integer", name)}
		}
		return int(v), true, nil
	default:
		return 0, false, ToolInputError{Message: fmt.Sprintf("%s must be an integer", name)}
	}
}

func optionalFloatArg(args core.JSONObject, name string) (float64, bool, error) {
	value, ok := args[name]
	if !ok || value == nil {
		return 0, false, nil
	}
	switch v := value.(type) {
	case int:
		return float64(v), true, nil
	case int64:
		return float64(v), true, nil
	case float64:
		return v, true, nil
	default:
		return 0, false, ToolInputError{Message: fmt.Sprintf("%s must be a number", name)}
	}
}
