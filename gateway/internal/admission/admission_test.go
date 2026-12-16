package admission

import (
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
	l.release()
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
	NewLimiter("x", 1).release()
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
