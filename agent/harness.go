package agent

import (
	"context"
	"fmt"
	"sync"

	"github.com/idityage/goagent/core"
)

type Harness struct {
	mu        sync.Mutex
	cfg       RunConfig
	messages  []core.Message
	listeners []EventSink
	cancel    context.CancelFunc
	running   bool
	runID     int64
}

func NewHarness(cfg RunConfig, messages []core.Message) *Harness {
	return &Harness{cfg: cfg, messages: append([]core.Message(nil), messages...)}
}

func (h *Harness) Messages() []core.Message {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]core.Message(nil), h.messages...)
}

func (h *Harness) Subscribe(listener EventSink) func() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.listeners = append(h.listeners, listener)
	return func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		for i, candidate := range h.listeners {
			if fmt.Sprintf("%p", candidate) == fmt.Sprintf("%p", listener) {
				h.listeners = append(h.listeners[:i], h.listeners[i+1:]...)
				return
			}
		}
	}
}

func (h *Harness) Cancel() {
	h.mu.Lock()
	cancel := h.cancel
	h.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (h *Harness) Prompt(ctx context.Context, content string, emit EventSink) error {
	return h.run(ctx, core.NewUserMessage(content), true, emit)
}

func (h *Harness) Continue(ctx context.Context, emit EventSink) error {
	return h.run(ctx, core.Message{}, false, emit)
}

func (h *Harness) run(ctx context.Context, prompt core.Message, appendPrompt bool, emit EventSink) error {
	h.mu.Lock()
	if h.running {
		h.mu.Unlock()
		return fmt.Errorf("agent harness is already running")
	}
	runCtx, cancel := context.WithCancel(ctx)
	h.running = true
	h.cancel = cancel
	h.runID++
	runID := h.runID
	if appendPrompt {
		h.messages = append(h.messages, prompt)
	}
	h.mu.Unlock()

	defer func() {
		cancel()
		h.mu.Lock()
		if h.runID == runID {
			h.cancel = nil
		}
		h.running = false
		h.mu.Unlock()
	}()

	sink := func(event Event) error {
		h.mu.Lock()
		listeners := append([]EventSink(nil), h.listeners...)
		h.mu.Unlock()
		for _, listener := range listeners {
			if listener != nil {
				if err := listener(event); err != nil {
					return err
				}
			}
		}
		if emit != nil {
			return emit(event)
		}
		return nil
	}

	h.mu.Lock()
	transcript := h.messages
	h.mu.Unlock()
	err := Run(runCtx, h.cfg, &transcript, sink)
	h.mu.Lock()
	h.messages = transcript
	h.mu.Unlock()
	return err
}
