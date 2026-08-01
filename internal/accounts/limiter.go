package accounts

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
)

// Limiter is a context-aware semaphore for one reverse account. A release
// callback is idempotent so error paths cannot accidentally underflow usage.
type Limiter struct {
	capacity int
	tokens   chan struct{}
	active   atomic.Int64
}

func NewLimiter(capacity int) (*Limiter, error) {
	if capacity <= 0 {
		return nil, fmt.Errorf("account concurrency must be positive")
	}
	return &Limiter{
		capacity: capacity,
		tokens:   make(chan struct{}, capacity),
	}, nil
}

func (l *Limiter) Capacity() int { return l.capacity }

func (l *Limiter) Active() int { return int(l.active.Load()) }

func (l *Limiter) Acquire(ctx context.Context) (func(), error) {
	select {
	case l.tokens <- struct{}{}:
		l.active.Add(1)
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	var once sync.Once
	release := func() {
		once.Do(func() {
			<-l.tokens
			l.active.Add(-1)
		})
	}
	return release, nil
}
