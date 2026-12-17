package circuit

import (
	"sync"
	"testing"
	"time"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func newTest(cfg Config) (*Breaker, *clock, *[]Event) {
	c := &clock{t: time.Unix(1_000_000, 0)}
	var events []Event
	b := New("up", cfg, c.now, func(e Event) { events = append(events, e) })
	return b, c, &events
}

var cfg = Config{Window: 10 * time.Second, MinRequests: 10, FailureRatio: 0.5, OpenDuration: 5 * time.Second, HalfOpenRequests: 2}

func record(b *Breaker, o Outcome, n int) {
	for i := 0; i < n; i++ {
		t, ok, _ := b.Allow()
		if ok {
			b.Record(t, o)
		}
	}
}

func TestStaysClosedBelowMinRequests(t *testing.T) {
	b, _, _ := newTest(cfg)
	record(b, Failure, 9)
	if b.State() != Closed {
		t.Fatal("must not open below min_requests")
	}
}

func TestOpensOnFailureRatioAndRejects(t *testing.T) {
	b, c, ev := newTest(cfg)
	record(b, Success, 5)
	record(b, Failure, 4)
	if b.State() != Closed {
		t.Fatal("9 requests: below min")
	}
	record(b, Failure, 1) // 10 requests, 5 failures = 0.5
	if b.State() != Open {
		t.Fatalf("want open, got %v", b.State())
	}
	if e := (*ev)[0]; e.Reason != ReasonFailureRatio || e.Requests != 10 || e.Failures != 5 {
		t.Fatalf("event %+v", e)
	}
	_, ok, retry := b.Allow()
	if ok || retry != 5*time.Second {
		t.Fatalf("open: want reject with retry 5s, got ok=%v retry=%v", ok, retry)
	}
	c.advance(2 * time.Second)
	if _, ok, retry := b.Allow(); ok || retry != 3*time.Second {
		t.Fatalf("retry-after must count down: %v", retry)
	}
}

func TestIgnoredOutcomesDoNotCount(t *testing.T) {
	b, _, _ := newTest(cfg)
	record(b, Ignore, 100) // client cancels, gateway rejections
	record(b, Failure, 9)
	if b.State() != Closed {
		t.Fatal("ignored outcomes must not count toward min_requests")
	}
}

func TestOldBucketsExpire(t *testing.T) {
	b, c, _ := newTest(cfg)
	record(b, Failure, 9)
	c.advance(11 * time.Second) // window passed
	record(b, Failure, 1)
	record(b, Success, 9)
	if b.State() != Closed {
		t.Fatal("failures older than the window must not count")
	}
}

func TestHalfOpenTrialsCloseOnSuccess(t *testing.T) {
	b, c, ev := newTest(cfg)
	record(b, Failure, 10)
	c.advance(5 * time.Second)
	t1, ok1, _ := b.Allow()
	t2, ok2, _ := b.Allow()
	_, ok3, _ := b.Allow()
	if !ok1 || !ok2 || ok3 || !t1.Trial() || !t2.Trial() || b.State() != HalfOpen {
		t.Fatalf("half-open must admit exactly 2 trials: %v %v %v", ok1, ok2, ok3)
	}
	b.Record(t1, Success)
	if b.State() != HalfOpen {
		t.Fatal("one success of two must not close")
	}
	b.Record(t2, Success)
	if b.State() != Closed {
		t.Fatal("all trials succeeded: must close")
	}
	last := (*ev)[len(*ev)-1]
	if last.Reason != ReasonTrialsSucceeded || last.To != "closed" {
		t.Fatalf("event %+v", last)
	}
	// Window was cleared: earlier failures do not reopen it.
	record(b, Failure, 1)
	if b.State() != Closed {
		t.Fatal("window must restart after closing")
	}
}

func TestHalfOpenTrialFailureReopens(t *testing.T) {
	b, c, _ := newTest(cfg)
	record(b, Failure, 10)
	c.advance(5 * time.Second)
	t1, _, _ := b.Allow()
	b.Record(t1, Failure)
	if b.State() != Open {
		t.Fatal("trial failure must reopen")
	}
	if _, ok, retry := b.Allow(); ok || retry != 5*time.Second {
		t.Fatal("reopened: full open duration again")
	}
}

func TestIgnoredTrialFreesSlotAndStaleTrialIgnored(t *testing.T) {
	b, c, _ := newTest(cfg)
	record(b, Failure, 10)
	c.advance(5 * time.Second)
	t1, _, _ := b.Allow()
	t2, _, _ := b.Allow()
	b.Record(t1, Ignore) // e.g. the trial was rejected locally (rate limit)
	t3, ok, _ := b.Allow()
	if !ok {
		t.Fatal("an ignored trial must free its slot")
	}
	b.Reset()
	b.Record(t2, Failure) // stale: belongs to the previous half-open generation
	b.Record(t3, Failure)
	if b.State() != Closed {
		t.Fatal("stale trial results must be ignored after a reset")
	}
}

func TestManualOpenStaysOpenUntilReset(t *testing.T) {
	b, c, ev := newTest(cfg)
	b.ForceOpen()
	c.advance(time.Hour)
	if _, ok, _ := b.Allow(); ok || b.State() != Open {
		t.Fatal("forced open must not half-open by itself")
	}
	if !b.Snapshot().Forced {
		t.Fatal("snapshot must show forced")
	}
	b.Reset()
	if _, ok, _ := b.Allow(); !ok {
		t.Fatal("reset must close")
	}
	if (*ev)[0].Reason != ReasonManualOpen || (*ev)[1].Reason != ReasonManualReset {
		t.Fatalf("events %+v", *ev)
	}
}

func TestConcurrentUseRace(t *testing.T) {
	b, c, _ := newTest(Config{Window: time.Second, MinRequests: 5, FailureRatio: 0.3, OpenDuration: time.Millisecond, HalfOpenRequests: 3})
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 2000; i++ {
				tk, ok, _ := b.Allow()
				if ok {
					b.Record(tk, Outcome((i+g)%3))
				}
				if i%50 == 0 {
					c.advance(time.Millisecond)
				}
				if i%500 == 0 {
					_ = b.Snapshot()
				}
			}
		}(g)
	}
	wg.Wait()
	s := b.Snapshot()
	if s.TrialsAdmitted > 3 {
		t.Fatalf("half-open trials exceeded the bound: %d", s.TrialsAdmitted)
	}
}
