package tui

import (
	"context"
	"sync"

	"github.com/idityage/goagent/coding"
)

type PermissionCacheKey struct {
	Action coding.Action
	Target string
}

type Decision = string

const (
	DecisionAllowOnce    Decision = "allow_once"
	DecisionAllowSession Decision = "allow_session"
	DecisionDeny         Decision = "deny"
)

type PermissionPrompt struct {
	Request coding.PermissionRequest
	Reply   chan Decision
}

type TUIPermissionPolicy struct {
	requests chan PermissionPrompt
	mu       sync.Mutex
	cache    map[PermissionCacheKey]bool
}

func NewTUIPermissionPolicy() *TUIPermissionPolicy {
	return &TUIPermissionPolicy{
		requests: make(chan PermissionPrompt),
		cache:    make(map[PermissionCacheKey]bool),
	}
}

func (p *TUIPermissionPolicy) Requests() <-chan PermissionPrompt {
	return p.requests
}

func (p *TUIPermissionPolicy) Allow(ctx context.Context, req coding.PermissionRequest) error {
	if req.Action == coding.ActionRead {
		return nil
	}

	key := PermissionCacheKey{
		Action: req.Action,
	}
	if req.Action == coding.ActionBash {
		key.Target = req.Command
	} else {
		key.Target = req.Path
	}

	p.mu.Lock()
	cached, ok := p.cache[key]
	p.mu.Unlock()
	if ok && cached {
		return nil
	}

	reply := make(chan Decision, 1)
	select {
	case p.requests <- PermissionPrompt{Request: req, Reply: reply}:
	case <-ctx.Done():
		return ctx.Err()
	}

	select {
	case dec := <-reply:
		if dec == DecisionAllowSession {
			p.mu.Lock()
			p.cache[key] = true
			p.mu.Unlock()
			return nil
		}
		if dec == DecisionAllowOnce {
			return nil
		}
		return coding.PermissionDeniedError{Request: req}
	case <-ctx.Done():
		return ctx.Err()
	}
}
