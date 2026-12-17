package admission

import (
	"math"
	"sync"
	"time"
)

// TokenBucket is a classic token bucket: capacity `burst`, refilled at `rate`
// tokens per second. A nil *TokenBucket allows everything (rate limiting off).
type TokenBucket struct {
	name   string
	mu     sync.Mutex
	rate   float64
	burst  float64
	tokens float64
	last   time.Time
	now    func() time.Time
}

func NewTokenBucket(name string, rate float64, burst int, now func() time.Time) *TokenBucket {
	if rate <= 0 {
		return nil
	}
	if now == nil {
		now = time.Now
	}
	return &TokenBucket{name: name, rate: rate, burst: float64(burst), tokens: float64(burst), last: now(), now: now}
}

func (b *TokenBucket) Name() string { return b.name }

// Allow takes one token. When none is available it returns the time until one will be.
func (b *TokenBucket) Allow() (bool, time.Duration) {
	if b == nil {
		return true, 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	if elapsed := now.Sub(b.last).Seconds(); elapsed > 0 {
		b.tokens = math.Min(b.burst, b.tokens+elapsed*b.rate)
		b.last = now
	}
	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}
	wait := time.Duration((1 - b.tokens) / b.rate * float64(time.Second))
	return false, wait
}

// Refund returns one token taken by Allow (when a later admission stage
// rejected the request, so the token was not used). Never exceeds burst.
func (b *TokenBucket) Refund() {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.tokens = math.Min(b.burst, b.tokens+1)
	b.mu.Unlock()
}

// Tokens returns the current token count (for status endpoints).
func (b *TokenBucket) Tokens() float64 {
	if b == nil {
		return math.Inf(1)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.tokens
}
