package queue

import (
	"context"
	"errors"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"flowshield/gateway/internal/admission"
)

type clock struct{ ns atomic.Int64 }

func (c *clock) now() time.Time          { return time.Unix(0, c.ns.Load()) }
func (c *clock) advance(d time.Duration) { c.ns.Add(int64(d)) }

func one(l *admission.Limiter) []admission.Claim { return []admission.Claim{{L: l, N: 1}} }

// waitFor polls a condition (no fixed sleeps): queue state changes are
// asynchronous with respect to the test goroutine.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

type result struct {
	p   *admission.Permit
	err error
	id  int
}

func admitAsync(s *Scheduler, ctx context.Context, q *Queue, c []admission.Claim, id int, out chan<- result) {
	go func() {
		p, _, _, err := s.Admit(ctx, q, c, nil)
		out <- result{p, err, id}
	}()
}

func TestFastPathAndNoWait(t *testing.T) {
	s := New(10, 0, nil, nil)
	l := admission.NewLimiter("l", 1)
	reject := s.NewQueue(Config{Name: "r"})
	p, _, queued, err := s.Admit(context.Background(), reject, one(l), nil)
	if err != nil || p == nil || queued {
		t.Fatalf("fast path: %v %v %v", p, err, queued)
	}
	_, full, _, err := s.Admit(context.Background(), reject, one(l), nil)
	if !errors.Is(err, ErrNoWait) || full != l {
		t.Fatalf("want ErrNoWait with full limiter, got %v %v", err, full)
	}
	p.Release()
	if l.InFlight() != 0 {
		t.Fatal("permit leaked")
	}
}

func TestWaiterGrantedOnReleaseFIFO(t *testing.T) {
	s := New(100, time.Hour, nil, nil)
	l := admission.NewLimiter("l", 1)
	q := s.NewQueue(Config{Name: "q", MaxLength: 10, MaxWait: 5 * time.Second})
	first, _, _, _ := s.Admit(context.Background(), q, one(l), nil)
	out := make(chan result, 3)
	for i := 0; i < 3; i++ {
		admitAsync(s, context.Background(), q, one(l), i, out)
		waitFor(t, "enqueue", func() bool { return s.Waiting() == int64(i+1) })
	}
	first.Release()
	for i := 0; i < 3; i++ {
		r := <-out
		if r.err != nil || r.id != i {
			t.Fatalf("grant %d: got id %d err %v (FIFO order expected)", i, r.id, r.err)
		}
		r.p.Release()
	}
	if l.InFlight() != 0 || s.Waiting() != 0 {
		t.Fatalf("leak: inflight=%d waiting=%d", l.InFlight(), s.Waiting())
	}
}

func TestOverflowAndGlobalCap(t *testing.T) {
	s := New(3, time.Hour, nil, nil)
	l := admission.NewLimiter("l", 1)
	q1 := s.NewQueue(Config{Name: "q1", MaxLength: 2, MaxWait: 5 * time.Second})
	q2 := s.NewQueue(Config{Name: "q2", MaxLength: 5, MaxWait: 5 * time.Second})
	hold, _, _, _ := s.Admit(context.Background(), q1, one(l), nil)
	ctx, cancel := context.WithCancel(context.Background())
	out := make(chan result, 10)
	admitAsync(s, ctx, q1, one(l), 1, out)
	admitAsync(s, ctx, q1, one(l), 2, out)
	waitFor(t, "two waiters", func() bool { return s.Waiting() == 2 })
	if _, _, queued, err := s.Admit(ctx, q1, one(l), nil); !errors.Is(err, ErrQueueFull) || queued {
		t.Fatalf("q1 max_length: want ErrQueueFull, got %v", err)
	}
	admitAsync(s, ctx, q2, one(l), 3, out)
	waitFor(t, "three waiters", func() bool { return s.Waiting() == 3 })
	if _, _, _, err := s.Admit(ctx, q2, one(l), nil); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("global max_total: want ErrQueueFull, got %v", err)
	}
	cancel()
	for i := 0; i < 3; i++ {
		if r := <-out; !errors.Is(r.err, context.Canceled) {
			t.Fatalf("want cancellation, got %v", r.err)
		}
	}
	hold.Release()
	if s.Waiting() != 0 || l.InFlight() != 0 {
		t.Fatal("leak after cancellation")
	}
	if st := s.Stats(); st[0].Overflow != 1 || st[1].Overflow != 1 || st[0].Cancelled != 2 {
		t.Fatalf("stats: %+v", st)
	}
}

func TestMaxWaitAndDeadline(t *testing.T) {
	s := New(10, time.Hour, nil, nil)
	l := admission.NewLimiter("l", 1)
	q := s.NewQueue(Config{Name: "q", MaxLength: 10, MaxWait: 20 * time.Millisecond})
	hold, _, _, _ := s.Admit(context.Background(), q, one(l), nil)
	defer hold.Release()
	if _, _, queued, err := s.Admit(context.Background(), q, one(l), nil); !errors.Is(err, ErrQueueTimeout) || !queued {
		t.Fatalf("want queue timeout, got %v queued=%v", err, queued)
	}
	long := s.NewQueue(Config{Name: "long", MaxLength: 10, MaxWait: time.Minute})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, _, _, err := s.Admit(ctx, long, one(l), nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("want deadline, got %v", err)
	}
	if s.Waiting() != 0 {
		t.Fatal("waiters left behind")
	}
}

func TestPriorityThenAging(t *testing.T) {
	c := &clock{}
	s := New(100, 100*time.Millisecond, c.now, nil)
	l := admission.NewLimiter("l", 1)
	high := s.NewQueue(Config{Name: "high", Level: 1, MaxLength: 10, MaxWait: time.Minute})
	low := s.NewQueue(Config{Name: "low", Level: 3, MaxLength: 10, MaxWait: time.Minute})
	hold, _, _, _ := s.Admit(context.Background(), high, one(l), nil)
	out := make(chan result, 4)
	admitAsync(s, context.Background(), low, one(l), 0, out) // low arrives first
	waitFor(t, "low queued", func() bool { return s.Waiting() == 1 })
	admitAsync(s, context.Background(), high, one(l), 1, out)
	waitFor(t, "high queued", func() bool { return s.Waiting() == 2 })
	hold.Release()
	r := <-out
	if r.id != 1 {
		t.Fatalf("high priority must be served first, got id %d", r.id)
	}
	// Age the low waiter by 3 intervals (level 3 → 0), then a fresh high
	// waiter arrives (level 1): the aged low waiter now outranks it.
	c.advance(300 * time.Millisecond)
	admitAsync(s, context.Background(), high, one(l), 2, out)
	waitFor(t, "high queued again", func() bool { return s.Waiting() == 2 })
	r.p.Release()
	r = <-out
	if r.id != 0 {
		t.Fatalf("aged low-priority waiter must be served (starvation prevention), got id %d", r.id)
	}
	r.p.Release()
	r = <-out
	r.p.Release()
	if l.InFlight() != 0 || s.Waiting() != 0 {
		t.Fatal("leak")
	}
}

func TestWeightedFairness(t *testing.T) {
	s := New(1000, time.Hour, nil, nil)
	l := admission.NewLimiter("l", 1)
	heavy := s.NewQueue(Config{Name: "heavy", Level: 2, Weight: 3, MaxLength: 100, MaxWait: time.Minute})
	light := s.NewQueue(Config{Name: "light", Level: 2, Weight: 1, MaxLength: 100, MaxWait: time.Minute})
	hold, _, _, _ := s.Admit(context.Background(), heavy, one(l), nil)
	out := make(chan result, 80)
	for i := 0; i < 40; i++ {
		admitAsync(s, context.Background(), heavy, one(l), 1, out)
		admitAsync(s, context.Background(), light, one(l), 2, out)
	}
	waitFor(t, "80 waiters", func() bool { return s.Waiting() == 80 })
	hold.Release()
	counts := map[int]int{}
	for i := 0; i < 40; i++ { // first 40 grants, both queues still backlogged
		r := <-out
		counts[r.id]++
		r.p.Release()
	}
	if counts[1] < 27 || counts[1] > 33 {
		t.Fatalf("weight 3:1 should give ≈30:10 of 40 grants, got %v", counts)
	}
	for i := 0; i < 40; i++ {
		(<-out).p.Release()
	}
	if l.InFlight() != 0 {
		t.Fatal("leak")
	}
}

func TestBlockedHeadIsSkipped(t *testing.T) {
	s := New(100, time.Hour, nil, nil)
	app := admission.NewLimiter("app", 1)
	db := admission.NewLimiter("db", 1)
	writes := s.NewQueue(Config{Name: "writes", Level: 0, MaxLength: 10, MaxWait: time.Minute})
	reads := s.NewQueue(Config{Name: "reads", Level: 3, MaxLength: 10, MaxWait: time.Minute})
	dbHold, _, _, _ := s.Admit(context.Background(), writes, one(db), nil) // budget exhausted
	appHold, _, _, _ := s.Admit(context.Background(), reads, one(app), nil)
	out := make(chan result, 2)
	admitAsync(s, context.Background(), writes, []admission.Claim{{L: db, N: 1}, {L: app, N: 1}}, 1, out)
	admitAsync(s, context.Background(), reads, one(app), 2, out)
	waitFor(t, "2 waiters", func() bool { return s.Waiting() == 2 })
	appHold.Release() // app capacity free, db still full: the write cannot use it
	r := <-out
	if r.id != 2 {
		t.Fatalf("freed app slot must go to the waiter that can use it, got id %d", r.id)
	}
	if db.InFlight() != 1 {
		t.Fatal("rollback failed: blocked head left units on a limiter")
	}
	r.p.Release()
	dbHold.Release()
	r = <-out
	r.p.Release()
	if app.InFlight() != 0 || db.InFlight() != 0 {
		t.Fatal("leak")
	}
}

func TestRejectWhereAndClose(t *testing.T) {
	s := New(100, time.Hour, nil, nil)
	l := admission.NewLimiter("l", 1)
	q := s.NewQueue(Config{Name: "q", MaxLength: 10, MaxWait: time.Minute})
	hold, _, _, _ := s.Admit(context.Background(), q, one(l), nil)
	errOpen, errDown := errors.New("open"), errors.New("down")
	out := make(chan error, 3)
	for _, tag := range []string{"a", "b", "a"} {
		go func() { _, _, _, err := s.Admit(context.Background(), q, one(l), tag); out <- err }()
	}
	waitFor(t, "3 waiters", func() bool { return s.Waiting() == 3 })
	if n := s.RejectWhere(func(tag any) bool { return tag == "a" }, errOpen); n != 2 {
		t.Fatalf("rejected %d, want 2", n)
	}
	for i := 0; i < 2; i++ {
		if err := <-out; !errors.Is(err, errOpen) {
			t.Fatalf("want errOpen, got %v", err)
		}
	}
	s.Close(errDown)
	if err := <-out; !errors.Is(err, errDown) {
		t.Fatalf("want errDown, got %v", err)
	}
	if _, _, _, err := s.Admit(context.Background(), q, one(l), "c"); !errors.Is(err, errDown) {
		t.Fatalf("closed scheduler must refuse waiting: %v", err)
	}
	hold.Release()
}

func TestLIFOServesNewestAndEvictsOldest(t *testing.T) {
	s := New(100, time.Hour, nil, nil)
	l := admission.NewLimiter("l", 1)
	q := s.NewQueue(Config{Name: "q", LIFO: true, MaxLength: 2, MaxWait: time.Minute})
	hold, _, _, _ := s.Admit(context.Background(), q, one(l), nil)
	out := make(chan result, 3)
	for i := 0; i < 3; i++ {
		admitAsync(s, context.Background(), q, one(l), i, out)
		if i < 2 {
			waitFor(t, "enqueue", func() bool { return s.Waiting() == int64(i+1) })
		}
	}
	r := <-out // the oldest (id 0) is evicted when the third arrives
	if r.id != 0 || !errors.Is(r.err, ErrQueueFull) {
		t.Fatalf("want oldest evicted with ErrQueueFull, got id %d %v", r.id, r.err)
	}
	waitFor(t, "2 waiting", func() bool { return s.Waiting() == 2 })
	hold.Release()
	r = <-out
	if r.id != 2 {
		t.Fatalf("LIFO must serve the newest, got %d", r.id)
	}
	r.p.Release()
	(<-out).p.Release()
}

// TestStressNoLeaksNoDoubleGrant runs many requests with random cancellation,
// short waits and random hold times through hierarchical claims, under -race.
// Invariants: every Admit returns exactly one of permit/error; after all
// goroutines finish, every limiter is back to 0 and no waiter remains; a
// limit is never exceeded.
func TestStressNoLeaksNoDoubleGrant(t *testing.T) {
	s := New(200, 5*time.Millisecond, nil, nil)
	app := admission.NewLimiter("app", 8)
	budget := admission.NewLimiter("budget", 6)
	wls := []*admission.Limiter{admission.NewLimiter("w0", 4), admission.NewLimiter("w1", 5), nil}
	qs := []*Queue{
		s.NewQueue(Config{Name: "q0", Level: 0, MaxLength: 30, MaxWait: 3 * time.Millisecond}),
		s.NewQueue(Config{Name: "q1", Level: 2, Weight: 2, MaxLength: 30, MaxWait: 10 * time.Millisecond, LIFO: true}),
		s.NewQueue(Config{Name: "q2", Level: 3, MaxLength: 30, MaxWait: 20 * time.Millisecond}),
	}
	var granted, failed, overLimit atomic.Int64
	check := func() {
		if app.InFlight() > app.Limit() || budget.InFlight() > budget.Limit() {
			overLimit.Add(1)
		}
	}
	var wg sync.WaitGroup
	for i := 0; i < 3000; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			rng := rand.New(rand.NewPCG(uint64(i), 7))
			k := rng.IntN(3)
			cl := []admission.Claim{{L: wls[k], N: 1}}
			if k != 2 {
				cl = append(cl, admission.Claim{L: budget, N: int64(1 + rng.IntN(2))})
			}
			cl = append(cl, admission.Claim{L: app, N: 1})
			ctx, cancel := context.WithCancel(context.Background())
			if rng.IntN(4) == 0 {
				d := time.Duration(rng.IntN(3000)) * time.Microsecond
				go func() { time.Sleep(d); cancel() }()
			}
			defer cancel()
			p, _, _, err := s.Admit(ctx, qs[k], cl, k)
			if (p == nil) == (err == nil) {
				t.Errorf("Admit must return exactly one of permit/error: %v %v", p, err)
				return
			}
			if err != nil {
				failed.Add(1)
				return
			}
			granted.Add(1)
			check()
			time.Sleep(time.Duration(rng.IntN(500)) * time.Microsecond)
			if !p.Release() || p.Release() {
				t.Error("permit must release exactly once")
			}
		}(i)
		if i%100 == 0 && i > 0 {
			s.RejectWhere(func(tag any) bool { return tag == 1 }, errors.New("x"))
		}
	}
	wg.Wait()
	s.Kick()
	if app.InFlight() != 0 || budget.InFlight() != 0 || wls[0].InFlight() != 0 || wls[1].InFlight() != 0 {
		t.Fatalf("permits leaked: app=%d budget=%d w0=%d w1=%d", app.InFlight(), budget.InFlight(), wls[0].InFlight(), wls[1].InFlight())
	}
	if s.Waiting() != 0 {
		t.Fatalf("waiters left: %d", s.Waiting())
	}
	if overLimit.Load() != 0 {
		t.Fatal("a limit was exceeded")
	}
	if granted.Load() == 0 || failed.Load() == 0 {
		t.Fatalf("stress did not exercise both paths: granted=%d failed=%d", granted.Load(), failed.Load())
	}
	t.Logf("granted=%d failed=%d", granted.Load(), failed.Load())
}

// With both queues permanently backlogged, aging alone preserves the order
// (both age equally); the starvation guard gives the low queue every n-th grant.
func TestStarvationGuardUnderPermanentBacklog(t *testing.T) {
	for _, guard := range []int{0, 5} {
		s := New(1000, time.Hour, nil, nil) // aging out of the picture: strict priority
		s.SetStarvationGuard(guard)
		l := admission.NewLimiter("l", 1)
		high := s.NewQueue(Config{Name: "high", Level: 1, MaxLength: 500, MaxWait: time.Minute})
		low := s.NewQueue(Config{Name: "low", Level: 3, MaxLength: 500, MaxWait: time.Minute})
		hold, _, _, _ := s.Admit(context.Background(), high, one(l), nil)
		out := make(chan result, 400)
		for i := 0; i < 100; i++ { // low first: its waiters are the oldest
			admitAsync(s, context.Background(), low, one(l), 2, out)
		}
		waitFor(t, "low queued", func() bool { return s.Waiting() == 100 })
		for i := 0; i < 100; i++ {
			admitAsync(s, context.Background(), high, one(l), 1, out)
		}
		waitFor(t, "all queued", func() bool { return s.Waiting() == 200 })
		hold.Release()
		lowServed := 0
		for i := 0; i < 50; i++ { // while high is still backlogged
			r := <-out
			if r.id == 2 {
				lowServed++
			}
			r.p.Release()
		}
		switch {
		case guard == 0 && lowServed != 0:
			t.Fatalf("without the guard, strict priority serves only high while it is backlogged; low got %d", lowServed)
		case guard == 5 && (lowServed < 8 || lowServed > 12):
			t.Fatalf("guard 5: low must get ≈1 in 5 of 50 grants, got %d", lowServed)
		}
		for i := 0; i < 150; i++ {
			(<-out).p.Release()
		}
	}
}
