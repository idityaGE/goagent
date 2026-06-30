package fake

import (
	"context"
	"sync"

	"github.com/idityage/goagent/provider"
)

type Provider struct {
	mu      sync.Mutex
	scripts [][]provider.Event
	calls   int
}

func New(scripts ...[]provider.Event) *Provider {
	return &Provider{scripts: scripts}
}

func (p *Provider) Calls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

func (p *Provider) Stream(ctx context.Context, _ provider.Request, emit provider.EventSink) error {
	p.mu.Lock()
	index := p.calls
	p.calls++
	var script []provider.Event
	if index < len(p.scripts) {
		script = append([]provider.Event(nil), p.scripts[index]...)
	}
	p.mu.Unlock()

	for _, event := range script {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := emit(event); err != nil {
			return err
		}
	}
	return nil
}
