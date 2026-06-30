package provider

import (
	"context"

	"github.com/idityage/goagent/core"
)

type Request struct {
	Model    string
	System   string
	Messages []core.Message
	Tools    []core.ToolSpec
}

type ModelProvider interface {
	Stream(ctx context.Context, req Request, emit EventSink) error
}
