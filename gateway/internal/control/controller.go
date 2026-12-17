package control

import (
	"math"
	"sync"
	"time"

	"flowshield/gateway/internal/admission"
	"flowshield/gateway/internal/config"
)

// State is the controller's externally visible state.
type State string

const (
	StateWarmingUp        State = "warming_up" // no evaluated window yet
	StateSteady           State = "steady"     // last window healthy, limit unchanged
	StateIncreasing       State = "increasing"
	StateDecreasing       State = "decreasing"
	StateCooldown         State = "cooldown"
	StateInsufficientData State = "insufficient_data" // window closed with too few samples
	StateStale            State = "stale"             // no samples for stale_after
	StateFixed            State = "fixed"
)

// Observer receives decisions (metrics, logs). Called with the controller's
// lock held: implementations must be fast and must not call back.
type Observer interface {
	LimitChanged(Event)
	Decided(scope string, reason Reason)
}

// Controller owns the concurrency limit of one scope.
type Controller struct {
	mu       sync.Mutex
	scope    string
	cfg      config.ConcurrencyConfig
	alg      Algorithm
	limiter  *admission.Limiter
	now      func() time.Time
	observer Observer

	limit         float64 // controller (recommended) limit
	win           window
	lastSample    time.Time
	cooldownUntil time.Time
	healthyStreak int
	state         State
	lastChange    *Event
	lastReason    Reason
	lastStats     WindowStats
	windows       uint64
	idleResetDone bool
	directions    [20]int8 // recent change directions, for the oscillation indicator
	dirNext       int
	dirCount      int
	est           *estimator
	events        *eventRing
}

// New creates a controller and applies its initial limit to the limiter.
func New(scope string, cfg config.ConcurrencyConfig, limiter *admission.Limiter, now func() time.Time, obs Observer) *Controller {
	if now == nil {
		now = time.Now
	}
	c := &Controller{scope: scope, cfg: cfg, alg: newAlgorithm(cfg), limiter: limiter, now: now, observer: obs,
		est: newEstimator(5 * time.Minute), events: newEventRing(128)}
	t := now()
	c.win.reset(t)
	c.limit = float64(cfg.InitialLimit)
	c.state = StateWarmingUp
	if cfg.Algorithm == config.AlgorithmFixed {
		c.state = StateFixed
	}
	c.enforce()
	c.record(Event{At: t, Old: 0, New: cfg.InitialLimit, Reason: ReasonInitial})
	return c
}

func (c *Controller) Scope() string { return c.scope }

// Config returns the controller's current configuration.
func (c *Controller) Config() config.ConcurrencyConfig {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cfg
}
func (c *Controller) Limiter() *admission.Limiter { return c.limiter }

// enforce applies the right limit to the limiter for the operating mode.
func (c *Controller) enforce() {
	if c.cfg.Mode == config.ModeObserve {
		c.limiter.SetLimit(c.cfg.MaxLimit) // operator safety limit only
		return
	}
	c.limiter.SetLimit(c.rounded())
}

func (c *Controller) rounded() int { return int(math.Round(c.limit)) }

// Record adds a completed request. Never blocks on I/O.
func (c *Controller) Record(s Sample) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	c.lastSample = now
	c.idleResetDone = false
	c.win.add(s)
	c.maybeEvaluate(now)
}

// OnReject records that this scope's limit rejected a request (demand evidence).
func (c *Controller) OnReject() {
	c.mu.Lock()
	c.win.rejections++
	c.mu.Unlock()
}

// Tick closes expired windows and handles stale telemetry. Call periodically.
func (c *Controller) Tick() {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	c.maybeEvaluate(now)
	if c.cfg.Algorithm == config.AlgorithmFixed {
		return
	}
	if c.lastSample.IsZero() || now.Sub(c.lastSample) < c.cfg.StaleAfter {
		return
	}
	c.state = StateStale
	if c.cfg.IdleResetAfter > 0 && now.Sub(c.lastSample) >= c.cfg.IdleResetAfter && !c.idleResetDone {
		c.idleResetDone = true
		if c.limit > float64(c.cfg.InitialLimit) {
			c.apply(now, float64(c.cfg.InitialLimit), ReasonIdleReset, map[string]float64{
				"idle_s": now.Sub(c.lastSample).Seconds()}, false)
		}
	}
}

func (c *Controller) maybeEvaluate(now time.Time) {
	elapsed := now.Sub(c.win.start)
	ready := c.win.samples >= c.cfg.MinSamples && elapsed >= c.cfg.MinDuration
	if !ready && elapsed < c.cfg.MaxDuration {
		return
	}
	limitNow := c.rounded()
	if c.cfg.Mode == config.ModeObserve {
		limitNow = int(c.limiter.Limit())
	}
	w := c.win.stats(now, c.cfg.LatencyPercentile, c.cfg.LatencyTarget, limitNow)
	hadActivity := c.win.samples > 0 || c.win.rejections > 0 || c.win.ignored > 0
	c.win.reset(now)
	if !hadActivity {
		return // idle window: nothing to learn; staleness is handled by Tick
	}
	c.windows++
	c.lastStats = w
	c.evaluate(now, w)
}

func (c *Controller) evaluate(now time.Time, w WindowStats) {
	cfg := c.cfg
	inCooldown := now.Before(c.cooldownUntil)
	sig := map[string]float64{"samples": float64(w.Samples), "error_ratio": w.ErrorRatio,
		"p50_ms": ms(w.P50), "px_ms": ms(w.PX), "target_ms": ms(cfg.LatencyTarget),
		"max_inflight": float64(w.MaxInFlight), "rejections": float64(w.Rejections), "goodput_rps": w.Goodput}

	if cfg.Algorithm == config.AlgorithmFixed {
		congested := w.ErrorRatio > cfg.MaxErrorRatio || (w.Samples >= cfg.MinSamples && w.PX > cfg.LatencyTarget)
		c.observeWindow(w, w.Samples >= cfg.MinSamples && !congested, congested)
		c.decided(ReasonFixed)
		return
	}

	failures := w.Errors + w.Timeouts
	// Shared guard 1: upstream failures. Decrease even on small windows if the
	// failures alone are numerous enough to be meaningful.
	if w.ErrorRatio > cfg.MaxErrorRatio && failures >= min(5, cfg.MinSamples) {
		reason := ReasonErrorRate
		if w.Timeouts >= w.Errors {
			reason = ReasonTimeouts
		}
		c.multiplicativeDecrease(now, reason, sig, inCooldown)
		c.observeWindow(w, false, true)
		return
	}
	// Shared guard 2: not enough evidence → hold (conservative: no increase).
	if w.Samples < cfg.MinSamples {
		c.state = StateInsufficientData
		c.healthyStreak = 0
		c.decided(ReasonHoldInsufficientData)
		c.observeWindow(w, false, false)
		return
	}
	// Shared guard 3: absolute latency target on the window percentile.
	if w.PX > cfg.LatencyTarget {
		c.multiplicativeDecrease(now, ReasonLatencyTarget, sig, inCooldown)
		c.observeWindow(w, false, true)
		return
	}

	c.healthyStreak++
	d := c.alg.Evaluate(Input{W: w, Limit: c.limit, InCooldown: inCooldown, HealthyStreak: c.healthyStreak})
	for k, v := range d.Signal {
		sig[k] = v
	}
	if d.Congested {
		c.healthyStreak = 0
	}
	c.observeWindow(w, !d.Congested, d.Congested)
	c.apply(now, d.Limit, d.Reason, sig, false)
}

func (c *Controller) multiplicativeDecrease(now time.Time, reason Reason, sig map[string]float64, inCooldown bool) {
	c.healthyStreak = 0
	if inCooldown {
		c.state = StateCooldown
		c.decided(ReasonHoldCooldown)
		return
	}
	factor := c.cfg.AIMD.DecreaseFactor
	if c.cfg.Algorithm == config.AlgorithmGradient {
		factor = c.cfg.Gradient.DecreaseFactor
	}
	next := c.limit * factor
	if math.Round(next) >= math.Round(c.limit) {
		next = math.Round(c.limit) - 1 // always make progress
	}
	c.apply(now, next, reason, sig, true)
}

// apply clamps, records and enforces a new controller limit.
func (c *Controller) apply(now time.Time, next float64, reason Reason, sig map[string]float64, multiplicative bool) {
	next = math.Max(float64(c.cfg.MinLimit), math.Min(float64(c.cfg.MaxLimit), next))
	old := c.rounded()
	c.limit = next
	nw := c.rounded()
	if multiplicative && nw < old {
		c.cooldownUntil = now.Add(c.cfg.Cooldown)
	}
	switch {
	case nw > old:
		c.state = StateIncreasing
	case nw < old:
		c.state = StateDecreasing
	case reason == ReasonHoldCooldown:
		c.state = StateCooldown
	case reason != ReasonIdleReset:
		c.state = StateSteady
	}
	c.decided(reason)
	if nw == old {
		return
	}
	dir := int8(1)
	if nw < old {
		dir = -1
	}
	c.directions[c.dirNext] = dir
	c.dirNext = (c.dirNext + 1) % len(c.directions)
	c.dirCount = min(c.dirCount+1, len(c.directions))
	c.enforce()
	c.record(Event{At: now, Old: old, New: nw, Reason: reason, Signal: sig})
}

func (c *Controller) decided(r Reason) {
	c.lastReason = r
	if c.observer != nil {
		c.observer.Decided(c.scope, r)
	}
}

func (c *Controller) record(e Event) {
	e.Scope, e.Algorithm, e.Mode = c.scope, c.cfg.Algorithm, c.cfg.Mode
	c.lastChange = &e
	c.events.add(e)
	if c.observer != nil {
		c.observer.LimitChanged(e)
	}
}

func (c *Controller) observeWindow(w WindowStats, healthy, congested bool) {
	c.est.observe(windowSummary{end: w.End, healthy: healthy, congested: congested,
		maxInFlight: w.MaxInFlight, goodput: w.Goodput, samples: w.Samples, p50: w.P50})
}

// oscillation returns the share of direction reversals among recent changes (0..1).
func (c *Controller) oscillation() float64 {
	if c.dirCount < 3 {
		return 0
	}
	rev := 0
	for i := 1; i < c.dirCount; i++ {
		a := c.directions[(c.dirNext-c.dirCount+i-1+len(c.directions))%len(c.directions)]
		b := c.directions[(c.dirNext-c.dirCount+i+len(c.directions))%len(c.directions)]
		if a != b {
			rev++
		}
	}
	return float64(rev) / float64(c.dirCount-1)
}

// Reconfigure applies new settings while keeping the learned limit (clamped).
// The algorithm's internal state is reset when the algorithm changes.
func (c *Controller) Reconfigure(cfg config.ConcurrencyConfig) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	old := c.rounded()
	if cfg.Algorithm != c.cfg.Algorithm {
		c.alg = newAlgorithm(cfg)
	}
	c.cfg = cfg
	if cfg.Algorithm == config.AlgorithmFixed {
		c.limit = float64(cfg.MaxLimit)
		c.state = StateFixed
	} else {
		c.limit = math.Max(float64(cfg.MinLimit), math.Min(float64(cfg.MaxLimit), c.limit))
	}
	c.enforce()
	c.record(Event{At: now, Old: old, New: c.rounded(), Reason: ReasonReconfigured})
}

// Snapshot is a consistent, copyable view of the controller.
type Snapshot struct {
	Scope            string                   `json:"scope"`
	Algorithm        string                   `json:"algorithm"`
	Mode             string                   `json:"mode"`
	State            State                    `json:"state"`
	Limit            int                      `json:"limit"` // controller limit (recommendation in observe mode)
	LimitExact       float64                  `json:"limit_exact"`
	EnforcedLimit    int64                    `json:"enforced_limit"` // what admission uses
	InFlight         int64                    `json:"inflight"`
	LastReason       Reason                   `json:"last_reason"`
	LastAdjustment   *Event                   `json:"last_adjustment,omitempty"`
	Baseline         time.Duration            `json:"baseline_latency_ns"`
	LastWindow       WindowStats              `json:"last_window"`
	WindowsEvaluated uint64                   `json:"windows_evaluated"`
	Oscillation      float64                  `json:"oscillation"`
	Estimate         Estimate                 `json:"estimate"`
	Config           config.ConcurrencyConfig `json:"config"`
}

func (c *Controller) Snapshot() Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	stale := c.cfg.Algorithm != config.AlgorithmFixed && (c.lastSample.IsZero() || now.Sub(c.lastSample) >= c.cfg.StaleAfter)
	s := Snapshot{Scope: c.scope, Algorithm: c.cfg.Algorithm, Mode: c.cfg.Mode, State: c.state,
		Limit: c.rounded(), LimitExact: c.limit, EnforcedLimit: c.limiter.Limit(), InFlight: c.limiter.InFlight(),
		LastReason: c.lastReason, Baseline: c.alg.Baseline(), LastWindow: c.lastStats, WindowsEvaluated: c.windows,
		Oscillation: c.oscillation(), Config: c.cfg,
		Estimate: c.est.estimate(now, c.alg.Baseline(), c.cfg.MinSamples, c.lastSample, stale)}
	if c.lastChange != nil {
		e := *c.lastChange
		s.LastAdjustment = &e
	}
	return s
}

// Events returns recent limit changes, oldest first.
func (c *Controller) Events() []Event { return c.events.recent() }

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
