package agent

import (
	"context"

	"github.com/idityage/goagent/core"
)

type ToolExecutor func(ctx context.Context, call core.ToolCall) (core.ToolResult, error)

type Tool struct {
	Spec     core.ToolSpec
	Executor ToolExecutor
}
