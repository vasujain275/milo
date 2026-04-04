package stream

import (
	"context"
	"log/slog"
)

// noopProducer is a no-op implementation that logs job intent
type noopProducer struct{}

// NewNoopProducer creates a NoopProducer for development/testing
func NewNoopProducer() Producer {
	return &noopProducer{}
}

// Enqueue logs the job intent and returns nil (no error)
// Jobs are effectively dropped but logged for visibility
func (p *noopProducer) Enqueue(ctx context.Context, job Job) error {
	slog.WarnContext(ctx, "NoopProducer: job not enqueued (dropped)",
		"type", job.Type,
		"data", job.Data,
	)
	return nil
}
