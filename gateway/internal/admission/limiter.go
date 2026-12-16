// Package admission implements the foundational, in-memory admission
// primitives: fixed concurrency limits and token-bucket rate limits.
// No I/O, no blocking: every decision is immediate (ADR-0006, ADR-0007).
package admission

import (
	"fmt"
	"sync/atomic"
)

// Limiter is a fixed concurrency limit with atomic accounting.
type Limiter struct {
	name     string
	limit    int64
	inflight atomic.Int64
}

func NewLimiter(name string, limit int) *Limiter {
	if limit < 1 {
		panic(fmt.Sprintf("admission: limiter %s: limit must be >= 1", name))
	}
	return &Limiter{name: name, limit: int64(limit)}
}

func (l *Limiter) Name() string    { return l.name }
func (l *Limiter) Limit() int64    { return l.limit }
func (l *Limiter) InFlight() int64 { return l.inflight.Load() }

// TryAcquire takes a slot if one is free. It never blocks.
func (l *Limiter) TryAcquire() bool {
	for {
		cur := l.inflight.Load()
		if cur >= l.limit {
			return false
		}
		if l.inflight.CompareAndSwap(cur, cur+1) {
			return true
		}
	}
}

// release returns a slot. Callers use Permit, which guarantees at most once.
func (l *Limiter) release() {
	if l.inflight.Add(-1) < 0 {
		panic("admission: limiter " + l.name + " released more often than acquired")
	}
}

// Permit holds slots on one or more limiters, acquired in order and released
// in reverse order exactly once.
type Permit struct {
	held     []*Limiter
	released atomic.Bool
}

// AcquireAll tries to take a slot on every limiter in order. On failure it
// releases what it took and returns the limiter that was full.
func AcquireAll(limiters ...*Limiter) (*Permit, *Limiter) {
	p := &Permit{held: make([]*Limiter, 0, len(limiters))}
	for _, l := range limiters {
		if l == nil {
			continue
		}
		if !l.TryAcquire() {
			p.Release()
			return nil, l
		}
		p.held = append(p.held, l)
	}
	return p, nil
}

// Release is idempotent and safe for concurrent use. It reports whether this
// call performed the release.
func (p *Permit) Release() bool {
	if p == nil || !p.released.CompareAndSwap(false, true) {
		return false
	}
	for i := len(p.held) - 1; i >= 0; i-- {
		p.held[i].release()
	}
	return true
}
