package control

import (
	"container/heap"
	"math"
	"sort"
	"testing"
	"time"

	"flowshield/gateway/internal/admission"
	"flowshield/gateway/internal/config"
)

// ---- deterministic discrete-event simulation ---------------------------------
//
// Backend: `workers` FIFO servers with service time `service` (both changeable
// over time), optional error probability (deterministic pattern). Arrivals:
// open model at `rate` req/s. Admission: the controller's limiter. Requests
// whose RTT exceeds `timeout` count as Timeout samples (like the gateway's
// upstream deadline). All time is simulated; no sleeps.

type event struct {
	at     time.Duration
	kind   int // 0 arrival, 1 completion, 2 tick
	rtt    time.Duration
	infl   int64
	permit *admission.Permit
	failed bool
}

type eventQ []event

func (q eventQ) Len() int { return len(q) }
func (q eventQ) Less(i, j int) bool {
	return q[i].at < q[j].at || (q[i].at == q[j].at && q[i].kind > q[j].kind)
}
func (q eventQ) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *eventQ) Push(x any)   { *q = append(*q, x.(event)) }
func (q *eventQ) Pop() any     { o := *q; x := o[len(o)-1]; *q = o[:len(o)-1]; return x }

type phase struct {
	until     time.Duration
	rate      float64 // arrivals per second
	workers   int
	service   time.Duration
	errorRate float64
}

type simResult struct {
	limitAt  map[time.Duration]int // sampled each second
	goodput  map[int]int           // per second: successes within slo
	rejected map[int]int
	timeouts map[int]int
	ctl      *Controller
	rec      *recorder
	lim      *admission.Limiter
	maxLimit int
	minLimit int
	maxInFl  int64
}

func simulate(t *testing.T, cfg config.ConcurrencyConfig, phases []phase, slo, timeout time.Duration) simResult {
	t.Helper()
	var now time.Duration
	base := time.Unix(1_700_000_000, 0)
	clock := func() time.Time { return base.Add(now) }
	lim := admission.NewLimiter("sim", cfg.InitialLimit)
	rec := &recorder{}
	ctl := New("sim", cfg, lim, clock, rec)
	res := simResult{limitAt: map[time.Duration]int{}, goodput: map[int]int{}, rejected: map[int]int{},
		timeouts: map[int]int{}, ctl: ctl, rec: rec, maxLimit: 0, minLimit: math.MaxInt}
	res.lim = lim

	q := &eventQ{}
	end := phases[len(phases)-1].until
	push := func(e event) { heap.Push(q, e) }
	push(event{at: 0, kind: 0})
	push(event{at: 0, kind: 2})
	freeAt := []time.Duration{} // per-worker next free time
	errCounter := 0.0
	phaseAt := func(at time.Duration) phase {
		for _, p := range phases {
			if at < p.until {
				return p
			}
		}
		return phases[len(phases)-1]
	}
	for q.Len() > 0 {
		e := heap.Pop(q).(event)
		if e.at > end {
			break
		}
		now = e.at
		p := phaseAt(now)
		sec := int(now / time.Second)
		switch e.kind {
		case 2: // tick + sampling
			ctl.Tick()
			if now%time.Second == 0 {
				res.limitAt[now] = int(lim.Limit())
			}
			l := int(lim.Limit())
			res.maxLimit = max(res.maxLimit, l)
			res.minLimit = min(res.minLimit, l)
			push(event{at: now + 250*time.Millisecond, kind: 2})
		case 0: // arrival
			if p.rate > 0 {
				push(event{at: now + time.Duration(float64(time.Second)/p.rate), kind: 0})
			}
			permit, full := admission.AcquireAll(lim)
			if full != nil {
				ctl.OnReject()
				res.rejected[sec]++
				continue
			}
			infl := lim.InFlight()
			res.maxInFl = max(res.maxInFl, infl)
			// resize worker pool to current phase
			for len(freeAt) < p.workers {
				freeAt = append(freeAt, now)
			}
			pool := freeAt[:p.workers]
			sort.Slice(pool, func(i, j int) bool { return pool[i] < pool[j] })
			start := max(now, pool[0])
			done := start + p.service
			pool[0] = done
			failed := false
			errCounter += p.errorRate
			if errCounter >= 1 {
				errCounter--
				failed = true
			}
			push(event{at: done, kind: 1, rtt: done - now, infl: infl, permit: permit, failed: failed})
		case 1: // completion
			out := Success
			rtt := e.rtt
			switch {
			case e.rtt > timeout:
				out, rtt = Timeout, timeout
				res.timeouts[sec]++
			case e.failed:
				out = UpstreamError
			case e.rtt <= slo:
				res.goodput[sec]++
			}
			ctl.Record(Sample{RTT: rtt, InFlight: e.infl, Outcome: out})
			e.permit.Release()
		}
	}
	return res
}

func sumRange(m map[int]int, from, to int) int {
	s := 0
	for i := from; i < to; i++ {
		s += m[i]
	}
	return s
}

func limitRange(r simResult, from, to time.Duration) (lo, hi int) {
	lo, hi = math.MaxInt, 0
	for at, l := range r.limitAt {
		if at >= from && at < to {
			lo, hi = min(lo, l), max(hi, l)
		}
	}
	return
}

func cfgFor(alg string) config.ConcurrencyConfig {
	c := config.DefaultConcurrency(256)
	c.Algorithm = alg
	c.LatencyTarget = 250 * time.Millisecond
	return c
}

const (
	slo     = 500 * time.Millisecond
	timeout = 2 * time.Second
	ms50    = 50 * time.Millisecond
)

// ---- convergence and goodput under sustained overload --------------------------

func TestGradientConvergesUnderOverload(t *testing.T) {
	r := simulate(t, cfgFor(config.AlgorithmGradient),
		[]phase{{until: 90 * time.Second, rate: 640, workers: 16, service: ms50}}, slo, timeout)
	lo, hi := limitRange(r, 30*time.Second, 90*time.Second)
	t.Logf("gradient limit range after 30s: [%d, %d]; goodput last 60s: %d/s", lo, hi, sumRange(r.goodput, 30, 90)/60)
	if lo < 16 || hi > 48 {
		t.Fatalf("limit should settle a little above capacity (16): got [%d, %d]", lo, hi)
	}
	if g := sumRange(r.goodput, 30, 90) / 60; g < 300 { // capacity 320/s
		t.Fatalf("goodput %d/s, want >= 300/s", g)
	}
	if sumRange(r.timeouts, 0, 90) != 0 {
		t.Fatal("no timeouts expected once protected")
	}
	if float64(hi-lo) > 0.5*float64(hi) {
		t.Fatalf("oscillation too large: [%d, %d]", lo, hi)
	}
}

func TestAIMDConvergesUnderOverload(t *testing.T) {
	r := simulate(t, cfgFor(config.AlgorithmAIMD),
		[]phase{{until: 120 * time.Second, rate: 640, workers: 16, service: ms50}}, slo, timeout)
	lo, hi := limitRange(r, 60*time.Second, 120*time.Second)
	t.Logf("aimd limit range after 60s: [%d, %d]; goodput: %d/s", lo, hi, sumRange(r.goodput, 60, 120)/60)
	// AIMD targets the absolute latency target (250 ms p90): queueing allowed up to ~5× service time.
	if lo < 16 || hi > 100 {
		t.Fatalf("limit out of expected band: [%d, %d]", lo, hi)
	}
	if g := sumRange(r.goodput, 60, 120) / 60; g < 300 {
		t.Fatalf("goodput %d/s, want >= 300/s", g)
	}
}

func TestStartsConservativelyAndNeverLeavesBounds(t *testing.T) {
	for _, alg := range []string{config.AlgorithmAIMD, config.AlgorithmGradient} {
		c := cfgFor(alg)
		c.MinLimit, c.InitialLimit, c.MaxLimit = 3, 4, 20
		r := simulate(t, c, []phase{
			{until: 30 * time.Second, rate: 2000, workers: 64, service: ms50},                   // huge capacity: pushes to max
			{until: 150 * time.Second, rate: 2000, workers: 1, service: 200 * time.Millisecond}, // pushes to min
		}, slo, timeout)
		if r.limitAt[0] != 4 {
			t.Fatalf("%s: initial limit %d, want 4", alg, r.limitAt[0])
		}
		if r.maxLimit > 20 || r.minLimit < 3 {
			t.Fatalf("%s: limit left [3,20]: saw [%d,%d]", alg, r.minLimit, r.maxLimit)
		}
		if r.maxInFl > 20 {
			t.Fatalf("%s: in-flight %d exceeded max_limit", alg, r.maxInFl)
		}
		if r.maxLimit != 20 || r.minLimit != 3 {
			t.Fatalf("%s: expected to reach both bounds, saw [%d,%d]", alg, r.minLimit, r.maxLimit)
		}
	}
}

// ---- changing capacity ---------------------------------------------------------

func TestAdaptsToCapacityDropAndRecovery(t *testing.T) {
	for _, alg := range []string{config.AlgorithmAIMD, config.AlgorithmGradient} {
		r := simulate(t, cfgFor(alg), []phase{
			{until: 60 * time.Second, rate: 400, workers: 16, service: ms50},
			{until: 120 * time.Second, rate: 400, workers: 4, service: ms50}, // 75 % of workers lost
			{until: 200 * time.Second, rate: 400, workers: 16, service: ms50},
		}, slo, timeout)
		before, _ := limitRange(r, 40*time.Second, 60*time.Second)
		_, during := limitRange(r, 90*time.Second, 120*time.Second)
		after, _ := limitRange(r, 170*time.Second, 200*time.Second)
		gDuring := sumRange(r.goodput, 80, 120) / 40
		gAfter := sumRange(r.goodput, 170, 200) / 30
		t.Logf("%s: limit before≥%d during≤%d after≥%d; goodput during %d/s (cap 80) after %d/s (cap 320)",
			alg, before, during, after, gDuring, gAfter)
		if during >= before {
			t.Fatalf("%s: limit must drop when capacity drops (before %d, during %d)", alg, before, during)
		}
		if gDuring < 70 {
			t.Fatalf("%s: goodput during degradation %d/s, want >= 70 of 80", alg, gDuring)
		}
		if after <= during || gAfter < 300 {
			t.Fatalf("%s: must recover: limit after %d (during %d), goodput %d/s", alg, after, during, gAfter)
		}
		if n := sumRange(r.timeouts, 0, 200); n > 0 {
			t.Fatalf("%s: %d timeouts", alg, n)
		}
	}
}

func TestGradientAdoptsLoadIndependentSlowdown(t *testing.T) {
	// Per-request service time rises 2.5× (backend slower, same 16 workers).
	// Shrinking the limit cannot lower latency; the controller must not
	// collapse to min_limit but re-baseline and keep using the 16 workers.
	r := simulate(t, cfgFor(config.AlgorithmGradient), []phase{
		{until: 60 * time.Second, rate: 480, workers: 16, service: ms50},
		{until: 120 * time.Second, rate: 480, workers: 16, service: 125 * time.Millisecond},
	}, slo, timeout)
	lo, _ := limitRange(r, 90*time.Second, 120*time.Second)
	g := sumRange(r.goodput, 90, 120) / 30
	t.Logf("slowdown: limit ≥ %d, goodput %d/s (capacity 128/s)", lo, g)
	if lo < 12 {
		t.Fatalf("limit collapsed to %d during a load-independent slowdown", lo)
	}
	if g < 115 {
		t.Fatalf("goodput %d/s, want >= 115 of 128", g)
	}
	if r.rec.reasons[ReasonBaselineReset] == 0 {
		t.Fatal("expected a baseline_reset_load_independent decision")
	}
}

// ---- insufficient evidence -------------------------------------------------------

func TestLowTrafficGivesNoEvidenceForIncrease(t *testing.T) {
	for _, alg := range []string{config.AlgorithmAIMD, config.AlgorithmGradient} {
		r := simulate(t, cfgFor(alg), []phase{{until: 120 * time.Second, rate: 30, workers: 16, service: ms50}}, slo, timeout)
		if r.maxLimit != 8 {
			t.Fatalf("%s: limit rose to %d without demand evidence (in-flight ≈ 2)", alg, r.maxLimit)
		}
		s := r.ctl.Snapshot()
		if s.LastReason != ReasonHoldNoDemand {
			t.Fatalf("%s: last reason %s, want %s", alg, s.LastReason, ReasonHoldNoDemand)
		}
		if s.Estimate.Kind != "lower_bound" {
			t.Fatalf("%s: with no congestion observed the estimate must be a lower bound, got %q", alg, s.Estimate.Kind)
		}
	}
}

func TestTooFewSamplesHold(t *testing.T) {
	c := cfgFor(config.AlgorithmAIMD)
	c.MinSamples = 50
	r := simulate(t, c, []phase{{until: 60 * time.Second, rate: 3, workers: 16, service: ms50}}, slo, timeout)
	s := r.ctl.Snapshot()
	if r.maxLimit != 8 || r.minLimit != 8 || s.State != StateInsufficientData || s.LastReason != ReasonHoldInsufficientData {
		t.Fatalf("expected hold with insufficient data, got limits [%d,%d] state %s reason %s", r.minLimit, r.maxLimit, s.State, s.LastReason)
	}
	if s.Estimate.Confidence != ConfidenceNone && s.Estimate.Confidence != ConfidenceLow {
		t.Fatalf("confidence should be none/low, got %s", s.Estimate.Confidence)
	}
}

// ---- failures ----------------------------------------------------------------------

func TestUpstreamErrorsReduceLimitAndRecover(t *testing.T) {
	for _, alg := range []string{config.AlgorithmAIMD, config.AlgorithmGradient} {
		r := simulate(t, cfgFor(alg), []phase{
			{until: 40 * time.Second, rate: 640, workers: 16, service: ms50},
			{until: 70 * time.Second, rate: 640, workers: 16, service: ms50, errorRate: 0.5},
			{until: 150 * time.Second, rate: 640, workers: 16, service: ms50},
		}, slo, timeout)
		before, _ := limitRange(r, 30*time.Second, 40*time.Second)
		_, during := limitRange(r, 65*time.Second, 70*time.Second)
		after, _ := limitRange(r, 140*time.Second, 150*time.Second)
		t.Logf("%s errors: before≥%d during≤%d after≥%d", alg, before, during, after)
		if during > max(2, before/4) {
			t.Fatalf("%s: sustained 50%% errors should cut the limit to ≤ 1/4 (before %d, during %d)", alg, before, during)
		}
		if after < 16 {
			t.Fatalf("%s: did not recover after errors stopped: %d", alg, after)
		}
		if r.rec.reasons[ReasonErrorRate] == 0 {
			t.Fatalf("%s: no %s event", alg, ReasonErrorRate)
		}
	}
}

func TestTimeoutsReduceLimit(t *testing.T) {
	// Unprotected-style start: high initial limit, slow backend → timeouts.
	c := cfgFor(config.AlgorithmAIMD)
	c.InitialLimit, c.LatencyTarget = 200, 10*time.Second // only the timeout signal can act
	r := simulate(t, c, []phase{{until: 60 * time.Second, rate: 400, workers: 4, service: 100 * time.Millisecond}}, slo, timeout)
	if r.limitAt[59*time.Second] >= 200 {
		t.Fatal("timeouts must reduce the limit")
	}
	if r.rec.reasons[ReasonTimeouts] == 0 {
		t.Fatal("expected timeouts_observed events")
	}
}

// ---- observe mode ------------------------------------------------------------------

func TestObserveModeAdvisesButEnforcesOnlySafetyLimit(t *testing.T) {
	c := cfgFor(config.AlgorithmGradient)
	c.Mode, c.MaxLimit = config.ModeObserve, 200
	r := simulate(t, c, []phase{{until: 60 * time.Second, rate: 640, workers: 16, service: ms50}}, slo, 10*time.Second)
	if r.minLimit != 200 || r.maxLimit != 200 {
		t.Fatalf("observe mode must enforce only max_limit, saw [%d,%d]", r.minLimit, r.maxLimit)
	}
	s := r.ctl.Snapshot()
	if s.EnforcedLimit != 200 || s.Limit >= 200 {
		t.Fatalf("recommendation should be below the safety limit under congestion: %+v", s.Limit)
	}
	if r.maxInFl <= int64(s.Limit) {
		t.Fatal("in observe mode traffic is not limited by the recommendation")
	}
}
