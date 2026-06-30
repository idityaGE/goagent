package tui

import (
	"github.com/idityage/goagent/agent"
	"github.com/idityage/goagent/coding"
)

type agentEventMsg struct {
	Event agent.Event
}

type runDoneMsg struct {
	Err error
}

type permissionRequestMsg struct {
	Request coding.PermissionRequest
	Reply   chan Decision
}
