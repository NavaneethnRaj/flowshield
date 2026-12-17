package control

import (
	"math/rand/v2"
	"sync"
	"testing"
	"time"

	"flowshield/gateway/internal/admission"
	"flowshield/gateway/internal/config"
)

type manualClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *manualClock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *manualClock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

type recorder struct {
	mu      sync.Mutex
	changes []Event
	reasons map[Reason]int
}

func (r *recorder) LimitChanged(e Event) {
	r.mu.Lock()
	r.changes = append(r.changes, e)
	r.mu.Unlock()
}
func (r *recorder) Decided(_ string, reason Reason) {
	r.mu.Lock()
	if r.reasons == nil {
		r.reasons = map[Reason]int{}
	}
	r.reasons[reason]++
	r.mu.Unlock()
}

func newTestController(alg string) (*Controller, *admission.Limiter, *manualClock, *recorder) {
	clk := &manualClock{t: time.Unix(1000, 0)}
	cfg := config.DefaultConcurrency(100)
	cfg.Algorithm = alg
	lim := admission.NewLimiter("t", cfg.InitialLimit)
	rec := &recorder{}
	return New("t", cfg, lim, clk.now, rec), lim, clk, rec
}

func TestFixedNeverChanges(t *testing.T) {
	clk := &manualClock{t: time.Unix(1000, 0)}
	cfg := config.DefaultConcurrency(42)
	cfg.Algorithm, cfg.InitialLimit, cfg.MinLimit = config.AlgorithmFixed, 42, 42
	lim := admission.NewLimiter("f", 1)
	c := New("f", cfg, lim, clk.now, nil)
	for i := 0; i < 1000; i++ {
		clk.add(10 * time.Millisecond)
		c.Record(Sample{RTT: 5 * time.Second, InFlight: 42, Outcome: Timeout})
		c.Tick()
	}
	if lim.Limit() != 42 || c.Snapshot().State != StateFixed {
		t.Fatalf("fixed limit changed: %d", lim.Limit())
	}
	if est := c.Snapshot().Estimate; est.CongestedWindows == 0 {
		t.Fatal("fixed controllers still estimate (advisory)")
	}
}

func TestInitialEventAndReasonsObservable(t *testing.T) {
	c, lim, clk, rec := newTestController(config.AlgorithmAIMD)
	if lim.Limit() != 8 || len(rec.changes) != 1 || rec.changes[0].Reason != ReasonInitial {
		t.Fatalf("initial event missing: %+v", rec.changes)
	}
	// One healthy, saturated window → additive increase with a recorded reason and signal.
	for i := 0; i < 25; i++ {
		clk.add(20 * time.Millisecond)
		c.Record(Sample{RTT: 30 * time.Millisecond, InFlight: 8, Outcome: Success})
	}
	if lim.Limit() != 9 {
		t.Fatalf("expected increase to 9, got %d", lim.Limit())
	}
	last := rec.changes[len(rec.changes)-1]
	if last.Reason != ReasonHeadroomIncrease || last.Old != 8 || last.New != 9 || last.Signal["max_inflight"] != 8 {
		t.Fatalf("unexpected event %+v", last)
	}
	s := c.Snapshot()
	if s.LastAdjustment == nil || s.LastAdjustment.Reason != ReasonHeadroomIncrease || s.State != StateIncreasing {
		t.Fatalf("snapshot does not expose last adjustment: %+v", s)
	}
}

func TestCooldownPreventsCascadingDecreases(t *testing.T) {
	c, lim, clk, _ := newTestController(config.AlgorithmAIMD)
	c.Reconfigure(func() config.ConcurrencyConfig { x := c.cfg; x.InitialLimit = 50; return x }())
	lim.SetLimit(50)
	c.limit = 50
	slow := func() {
		for i := 0; i < 25; i++ {
			clk.add(12 * time.Millisecond)
			c.Record(Sample{RTT: 3 * time.Second, InFlight: 50, Outcome: Success})
		}
	}
	slow() // first window → decrease
	first := lim.Limit()
	slow() // second window within cooldown (1s) → hold
	if lim.Limit() != first || c.Snapshot().LastReason != ReasonHoldCooldown {
		t.Fatalf("decrease during cooldown: %d → %d (%s)", first, lim.Limit(), c.Snapshot().LastReason)
	}
	clk.add(time.Second)
	slow()
	if lim.Limit() >= first {
		t.Fatal("decrease must resume after cooldown")
	}
}

func TestStaleTelemetryHoldsThenIdleResets(t *testing.T) {
	c, lim, clk, rec := newTestController(config.AlgorithmAIMD)
	c.mu.Lock()
	c.limit = 40
	c.enforce()
	c.mu.Unlock()
	c.Record(Sample{RTT: time.Millisecond, InFlight: 1, Outcome: Success})
	clk.add(31 * time.Second)
	c.Tick()
	if s := c.Snapshot(); s.State != StateStale || !s.Estimate.Stale || lim.Limit() != 40 {
		t.Fatalf("stale telemetry must hold the limit: state %s limit %d", s.State, lim.Limit())
	}
	clk.add(5 * time.Minute)
	c.Tick()
	if lim.Limit() != 8 || rec.changes[len(rec.changes)-1].Reason != ReasonIdleReset {
		t.Fatalf("idle reset to initial expected, got %d", lim.Limit())
	}
	c.Tick() // only once
	if n := len(rec.changes); rec.changes[n-1].Reason != ReasonIdleReset || rec.changes[n-2].Reason == ReasonIdleReset {
		t.Fatal("idle reset must happen once")
	}
}

func TestNeverStaleBeforeFirstSample(t *testing.T) {
	c, lim, clk, _ := newTestController(config.AlgorithmGradient)
	clk.add(time.Hour)
	c.Tick()
	if s := c.Snapshot(); s.State != StateWarmingUp || lim.Limit() != 8 || s.Estimate.Kind != "none" {
		t.Fatalf("idle-from-start controller must stay warming up at its initial limit: %+v", s.State)
	}
}

func TestReconfigureClampsLearnedLimit(t *testing.T) {
	c, lim, _, rec := newTestController(config.AlgorithmGradient)
	c.mu.Lock()
	c.limit = 60
	c.enforce()
	c.mu.Unlock()
	cfg := c.cfg
	cfg.MaxLimit = 30
	c.Reconfigure(cfg)
	if lim.Limit() != 30 || rec.changes[len(rec.changes)-1].Reason != ReasonReconfigured {
		t.Fatalf("expected clamp to 30, got %d", lim.Limit())
	}
	cfg.Algorithm = config.AlgorithmAIMD
	c.Reconfigure(cfg)
	if c.Snapshot().Algorithm != config.AlgorithmAIMD || lim.Limit() != 30 {
		t.Fatal("algorithm switch must keep the learned limit")
	}
}

// Property test: arbitrary sample streams never push the limit outside bounds.
func TestRandomStreamsStayInBounds(t *testing.T) {
	for _, alg := range []string{config.AlgorithmAIMD, config.AlgorithmGradient} {
		for seed := uint64(1); seed <= 20; seed++ {
			rng := rand.New(rand.NewPCG(seed, seed))
			clk := &manualClock{t: time.Unix(1000, 0)}
			cfg := config.DefaultConcurrency(50)
			cfg.Algorithm, cfg.MinLimit, cfg.InitialLimit = alg, 3, 10
			lim := admission.NewLimiter("p", 10)
			c := New("p", cfg, lim, clk.now, nil)
			for i := 0; i < 20000; i++ {
				clk.add(time.Duration(rng.IntN(20)) * time.Millisecond)
				switch rng.IntN(10) {
				case 0:
					c.OnReject()
				case 1:
					c.Tick()
				default:
					c.Record(Sample{RTT: time.Duration(rng.ExpFloat64() * float64(200*time.Millisecond)),
						InFlight: int64(rng.IntN(60)), Outcome: Outcome(rng.IntN(4))})
				}
				if l := lim.Limit(); l < 3 || l > 50 {
					t.Fatalf("%s seed %d: limit %d outside [3,50]", alg, seed, l)
				}
			}
		}
	}
}

// Concurrency safety: the request path records from many goroutines while
// the ticker and status readers run. Run with -race.
func TestConcurrentUse(t *testing.T) {
	c, lim, _, _ := newTestController(config.AlgorithmGradient)
	var wg sync.WaitGroup
	stop := make(chan struct{})
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 5000; j++ {
				p, full := admission.AcquireAll(lim)
				if full != nil {
					c.OnReject()
					continue
				}
				c.Record(Sample{RTT: time.Duration(j%50) * time.Millisecond, InFlight: lim.InFlight(), Outcome: Success})
				p.Release()
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				c.Tick()
				_ = c.Snapshot()
				_ = c.Events()
			}
		}
	}()
	time.Sleep(50 * time.Millisecond)
	close(stop)
	wg.Wait()
	if lim.InFlight() != 0 {
		t.Fatal("permits leaked")
	}
}
