package provider

import (
	"context"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/idityage/goagent/core"
)

const baseRetryDelay = 250 * time.Millisecond

func RetryDelay(attempt int, maxDelay time.Duration) time.Duration {
	if maxDelay <= 0 {
		return 0
	}
	delay := baseRetryDelay
	for range attempt {
		delay *= 2
	}
	if delay > maxDelay {
		delay = maxDelay
	}
	if delay <= 0 {
		return 0
	}
	if delay < 4 {
		return delay
	}
	jitter := time.Duration(rand.Int64N(int64(delay / 4)))
	return delay - delay/8 + jitter
}

func RetryEvent(attempt, maxRetries int, delay time.Duration, reason string, data core.JSONObject) Event {
	nextAttempt := attempt + 2
	maxAttempts := maxRetries + 1
	message := fmt.Sprintf("Retrying provider request %d/%d after %s", nextAttempt, maxAttempts, reason)
	if delay > 0 {
		message += fmt.Sprintf(" in %s", delay)
	}
	message += "."
	return Event{
		Type:        EventRetry,
		Attempt:     nextAttempt,
		MaxAttempts: maxAttempts,
		Delay:       delay,
		Message:     message,
		Data:        data,
	}
}

func WaitRetry(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		return ctx.Err() == nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func IsTransientStatus(code int) bool {
	return code == 408 || code == 409 || code == 425 || code == 429 || code >= 500
}
