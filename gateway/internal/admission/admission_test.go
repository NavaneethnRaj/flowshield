package admission

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLimiterEnforcesLimit(t *testing.T) {
	l := NewLimiter("u", 2)
	if !l.TryAcquire() || !l.TryAcquire() {
		t.Fatal("expected two slots")
	}
	if l.TryAcquire() {
		t.Fatal("third acquire must fail")
	}
	l.release(1)
	if !l.TryAcquire() {
		t.Fatal("slot should be free after release")
	}
}

func TestPermitReleaseIsIdempotentAndReverseOrdered(t *testing.T) {
	a, b := NewLimiter("a", 1), NewLimiter("b", 1)
	p, full := AcquireAll(a, b)
	if full != nil || a.InFlight() != 1 || b.InFlight() != 1 {
		t.Fatal("expected both acquired")
	}
	if !p.Release() || p.Release() {
		t.Fatal("first release must succeed, second must be a no-op")
	}
	if a.InFlight() != 0 || b.InFlight() != 0 {
		t.Fatal("slots not returned")
	}
}

func TestAcquireAllRollsBackOnFailure(t *testing.T) {
	a, b := NewLimiter("a", 5), NewLimiter("b", 1)
	if !b.TryAcquire() {
		t.Fatal()
	}
	p, full := AcquireAll(a, b)
	if p != nil || full != b {
		t.Fatalf("expected b to be reported full, got %v", full)
	}
	if a.InFlight() != 0 {
		t.Fatal("a must be rolled back")
	}
}

func TestReleaseWithoutAcquirePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	NewLimiter("x", 1).release(1)
}

// Many goroutines contend; observed concurrency must never exceed the limit and
// all permits must come back. Run with -race.
func TestLimiterConcurrentStress(t *testing.T) {
	const limit = 8
	l := NewLimiter("u", limit)
	var cur, peak, admitted, rejected atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 2000; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p, full := AcquireAll(l)
			if full != nil {
				rejected.Add(1)
				return
			}
			admitted.Add(1)
			n := cur.Add(1)
			for {
				pk := peak.Load()
				if n <= pk || peak.CompareAndSwap(pk, n) {
					break
				}
			}
			time.Sleep(50 * time.Microsecond)
			cur.Add(-1)
			p.Release()
			p.Release() // double release must be harmless
		}()
	}
	wg.Wait()
	if peak.Load() > limit {
		t.Fatalf("peak concurrency %d exceeded limit %d", peak.Load(), limit)
	}
	if l.InFlight() != 0 {
		t.Fatalf("leaked permits: %d", l.InFlight())
	}
	if admitted.Load()+rejected.Load() != 2000 || admitted.Load() == 0 {
		t.Fatalf("admitted=%d rejected=%d", admitted.Load(), rejected.Load())
	}
}

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

func TestTokenBucket(t *testing.T) {
	c := &fakeClock{t: time.Unix(1000, 0)}
	b := NewTokenBucket("r", 10, 2, c.now) // 10/s, burst 2
	for i := 0; i < 2; i++ {
		if ok, _ := b.Allow(); !ok {
			t.Fatal("burst should allow 2")
		}
	}
	ok, wait := b.Allow()
	if ok || wait != 100*time.Millisecond {
		t.Fatalf("expected reject with 100ms wait, got %v %v", ok, wait)
	}
	c.t = c.t.Add(100 * time.Millisecond)
	if ok, _ := b.Allow(); !ok {
		t.Fatal("token should have refilled")
	}
	c.t = c.t.Add(time.Hour)
	if b.Tokens() > 2 {
		t.Fatal("tokens must be capped at burst")
	}
}

func TestNilTokenBucketAllows(t *testing.T) {
	var b *TokenBucket = NewTokenBucket("off", 0, 0, nil)
	if ok, _ := b.Allow(); !ok {
		t.Fatal("disabled bucket must allow")
	}
}

func TestTokenBucketConcurrent(t *testing.T) {
	b := NewTokenBucket("r", 1, 100, nil) // ~100 tokens available during the test
	var ok atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 1000; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if a, _ := b.Allow(); a {
				ok.Add(1)
			}
		}()
	}
	wg.Wait()
	if n := ok.Load(); n < 100 || n > 102 {
		t.Fatalf("expected ~100 admitted, got %d", n)
	}
}

// ---- Phase 4 ------------------------------------------------------------------------

func TestWeightedClaimsAllOrNothing(t *testing.T) {
	route, budget, app := NewLimiter("route", 5), NewLimiter("budget", 4), NewLimiter("app", 1)
	p, full := AcquireClaims([]Claim{{L: route, N: 1}, {L: budget, N: 3}, {L: app, N: 1}})
	if p == nil || budget.InFlight() != 3 {
		t.Fatalf("weighted acquire failed: %v", full)
	}
	// budget has 1 unit left: a cost-3 claim must fail and roll back the route unit.
	p2, full := AcquireClaims([]Claim{{L: route, N: 1}, {L: budget, N: 3}, {L: app, N: 1}})
	if p2 != nil || full != budget || route.InFlight() != 1 {
		t.Fatalf("want rollback with budget full; route inflight=%d", route.InFlight())
	}
	released := 0
	p.OnRelease(func() { released++ })
	p.Release()
	p.Release()
	if released != 1 || route.InFlight()+budget.InFlight()+app.InFlight() != 0 {
		t.Fatalf("release hook ran %d times; inflight not zero", released)
	}
}

func TestTokenBucketRefund(t *testing.T) {
	now := time.Unix(0, 0)
	b := NewTokenBucket("b", 1, 2, func() time.Time { return now })
	b.Allow()
	b.Allow()
	if ok, _ := b.Allow(); ok {
		t.Fatal("bucket should be empty")
	}
	b.Refund()
	if ok, _ := b.Allow(); !ok {
		t.Fatal("refunded token must be usable")
	}
	b.Refund()
	b.Refund()
	b.Refund()
	if b.Tokens() != 2 {
		t.Fatalf("refund must not exceed burst: %v", b.Tokens())
	}
}

func TestClientLimiterPerClientBurstAndRefill(t *testing.T) {
	now := time.Unix(0, 0)
	c := NewClientLimiter("c", 10, 2, 100, time.Minute, func() time.Time { return now })
	for i := 0; i < 2; i++ {
		if ok, _ := c.Allow("a"); !ok {
			t.Fatal("burst of 2 expected")
		}
	}
	ok, wait := c.Allow("a")
	if ok || wait != 100*time.Millisecond {
		t.Fatalf("client a must be limited with 100ms wait, got %v %v", ok, wait)
	}
	if ok, _ := c.Allow("b"); !ok {
		t.Fatal("client b is independent of a")
	}
	now = now.Add(100 * time.Millisecond)
	if ok, _ := c.Allow("a"); !ok {
		t.Fatal("refilled after 100ms at 10/s")
	}
}

func TestClientLimiterBoundedAndExpires(t *testing.T) {
	now := time.Unix(0, 0)
	c := NewClientLimiter("c", 1, 1, 64*4, time.Minute, func() time.Time { return now })
	for i := 0; i < 10_000; i++ {
		c.Allow(fmt.Sprintf("client-%d", i))
	}
	if c.Len() > c.Capacity() || c.Capacity() != 256 {
		t.Fatalf("table must stay bounded: len=%d cap=%d", c.Len(), c.Capacity())
	}
	if c.Evictions() < 10_000-256 {
		t.Fatalf("evictions not counted: %d", c.Evictions())
	}
	now = now.Add(2 * time.Minute)
	c.Allow("fresh")
	c.Sweep()
	if c.Len() != 1 || c.Expired() == 0 {
		t.Fatalf("idle entries must expire: len=%d expired=%d", c.Len(), c.Expired())
	}
}

func TestClientLimiterNilAndRace(t *testing.T) {
	var nilC *ClientLimiter
	if ok, _ := nilC.Allow("x"); !ok || nilC.Len() != 0 {
		t.Fatal("nil limiter allows everything")
	}
	if NewClientLimiter("c", 0, 1, 10, time.Minute, nil) != nil {
		t.Fatal("rate 0 disables")
	}
	c := NewClientLimiter("c", 1000, 10, 1000, time.Minute, nil)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 2000; i++ {
				c.Allow(fmt.Sprintf("k%d", (i*g)%3000))
				if i%500 == 0 {
					c.Sweep()
				}
			}
		}(g)
	}
	wg.Wait()
	if c.Len() > c.Capacity() {
		t.Fatal("bound exceeded under concurrency")
	}
}
