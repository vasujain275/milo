package stream

import "context"

// Producer defines the interface for enqueueing async jobs
type Producer interface {
	Enqueue(ctx context.Context, job Job) error
}
