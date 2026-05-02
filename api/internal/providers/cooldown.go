package providers

import (
	"context"
	"sync"
	"time"
)

type cooldownState struct {
	mu    sync.Mutex
	until map[string]time.Time
}

var providerCooldowns = &cooldownState{
	until: make(map[string]time.Time),
}

// WaitForCooldown blocks until the provider cooldown has elapsed.
func WaitForCooldown(ctx context.Context, provider string) error {
	return providerCooldowns.wait(ctx, provider)
}

// SetCooldown extends the provider cooldown by the supplied duration.
func SetCooldown(provider string, delay time.Duration) {
	providerCooldowns.set(provider, delay)
}

func (s *cooldownState) wait(ctx context.Context, provider string) error {
	s.mu.Lock()
	until, ok := s.until[provider]
	if !ok || time.Now().After(until) {
		if ok {
			delete(s.until, provider)
		}
		s.mu.Unlock()
		return nil
	}
	delay := time.Until(until)
	s.mu.Unlock()

	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (s *cooldownState) set(provider string, delay time.Duration) {
	if delay <= 0 {
		return
	}

	until := time.Now().Add(delay)

	s.mu.Lock()
	if current, ok := s.until[provider]; !ok || until.After(current) {
		s.until[provider] = until
	}
	s.mu.Unlock()
}
