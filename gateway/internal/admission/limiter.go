// Package admission implements the foundational, in-memory admission
// primitives: fixed concurrency limits and token-bucket rate limits.
// No I/O, no blocking: every decision is immediate (ADR-0006, ADR-0007).
package admission

import (
	"fmt"
	"sync/atomic"
)

// Limiter is a concurrency limit with atomic accounting. The limit itself is
// atomic as well, so an adaptive controller can change it while requests are
// admitted; lowering it never affects requests already in flight.
type Limiter struct {
	name     string
	limit    atomic.Int64
	inflight atomic.Int64
}

func NewLimiter(name string, limit int) *Limiter {
	l := &Limiter{name: name}
	l.SetLimit(limit)
	return l
}

func (l *Limiter) Name() string    { return l.name }
func (l *Limiter) Limit() int64    { return l.limit.Load() }
func (l *Limiter) InFlight() int64 { return l.inflight.Load() }

// SetLimit changes the limit (minimum 1).
func (l *Limiter) SetLimit(limit int) {
	if limit < 1 {
		panic(fmt.Sprintf("admission: limiter %s: limit must be >= 1", l.name))
	}
	l.limit.Store(int64(limit))
}

// TryAcquire takes a slot if one is free. It never blocks.
func (l *Limiter) TryAcquire() bool { return l.TryAcquireN(1) }

// TryAcquireN takes n units (a weighted request) if they are all free.
func (l *Limiter) TryAcquireN(n int64) bool {
	for {
		cur := l.inflight.Load()
		if cur+n > l.limit.Load() {
			return false
		}
		if l.inflight.CompareAndSwap(cur, cur+n) {
			return true
		}
	}
}

// release returns units. Callers use Permit, which guarantees at most once.
func (l *Limiter) release(n int64) {
	if l.inflight.Add(-n) < 0 {
		panic("admission: limiter " + l.name + " released more often than acquired")
	}
}

// Claim asks for N units of a limiter (N defaults to 1).
type Claim struct {
	L *Limiter
	N int64
}

// Permit holds units on one or more limiters, acquired in order and released
// in reverse order exactly once.
type Permit struct {
	held      []Claim
	released  atomic.Bool
	onRelease func()
}

// AcquireAll tries to take a slot on every limiter in order. On failure it
// releases what it took and returns the limiter that was full.
func AcquireAll(limiters ...*Limiter) (*Permit, *Limiter) {
	claims := make([]Claim, 0, len(limiters))
	for _, l := range limiters {
		claims = append(claims, Claim{L: l, N: 1})
	}
	return AcquireClaims(claims)
}

// AcquireClaims takes every claim, all or nothing. Nil limiters are skipped.
// On failure everything taken so far is rolled back and the full limiter is returned.
func AcquireClaims(claims []Claim) (*Permit, *Limiter) {
	p := &Permit{held: make([]Claim, 0, len(claims))}
	for _, c := range claims {
		if c.L == nil {
			continue
		}
		if c.N < 1 {
			c.N = 1
		}
		if !c.L.TryAcquireN(c.N) {
			p.Release()
			return nil, c.L
		}
		p.held = append(p.held, c)
	}
	return p, nil
}

// OnRelease registers fn to run once after the permit is released (for
// example, to hand the freed capacity to a queued request). Set it before the
// permit is shared.
func (p *Permit) OnRelease(fn func()) { p.onRelease = fn }

// Release is idempotent and safe for concurrent use. It reports whether this
// call performed the release.
func (p *Permit) Release() bool {
	if p == nil || !p.released.CompareAndSwap(false, true) {
		return false
	}
	for i := len(p.held) - 1; i >= 0; i-- {
		p.held[i].L.release(p.held[i].N)
	}
	if p.onRelease != nil {
		p.onRelease()
	}
	return true
}
