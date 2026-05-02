package providers

import (
	"context"
	"testing"
	"time"
)

func TestCooldownWaitForCooldown(t *testing.T) {
	old := providerCooldowns
	providerCooldowns = &cooldownState{until: make(map[string]time.Time)}
	t.Cleanup(func() { providerCooldowns = old })

	SetCooldown("tmdb", 40*time.Millisecond)

	start := time.Now()
	if err := WaitForCooldown(context.Background(), "tmdb"); err != nil {
		t.Fatalf("WaitForCooldown returned error: %v", err)
	}
	if elapsed := time.Since(start); elapsed < 35*time.Millisecond {
		t.Fatalf("expected cooldown wait, got %s", elapsed)
	}

	start = time.Now()
	if err := WaitForCooldown(context.Background(), "tmdb"); err != nil {
		t.Fatalf("second WaitForCooldown returned error: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 10*time.Millisecond {
		t.Fatalf("expected cleared cooldown, got %s", elapsed)
	}
}
