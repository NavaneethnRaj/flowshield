package control

import (
	"math"
	"time"

	"flowshield/gateway/internal/config"
)

// Input is what an algorithm sees for one evaluated, healthy-enough window.
// Shared guards (insufficient samples, error ratio, absolute latency target,
// cooldown for multiplicative decreases) run in the Controller first.
type Input struct {
	W             WindowStats
	Limit         float64
	InCooldown    bool
	HealthyStreak int // consecutive healthy windows including this one
}

type Decision struct {
	Limit     float64
	Reason    Reason
	Congested bool
	Signal    map[string]float64
}

// Algorithm is justified as an interface: three implementations (ADR-0008).
type Algorithm interface {
	Name() string
	Evaluate(in Input) Decision
	// Baseline returns the algorithm's no-load latency estimate (0 if none).
	Baseline() time.Duration
}

func newAlgorithm(cfg config.ConcurrencyConfig) Algorithm {
	switch cfg.Algorithm {
	case config.AlgorithmAIMD:
		return &aimd{cfg: cfg.AIMD}
	case config.AlgorithmGradient:
		return &gradient{cfg: cfg.Gradient}
	default:
		return fixed{}
	}
}

// ---- fixed --------------------------------------------------------------

type fixed struct{}

func (fixed) Name() string            { return config.AlgorithmFixed }
func (fixed) Baseline() time.Duration { return 0 }
func (fixed) Evaluate(in Input) Decision {
	return Decision{Limit: in.Limit, Reason: ReasonFixed}
}

// ---- AIMD ----------------------------------------------------------------
//
// Healthy window (shared guards passed) and the limit was actually used
// (in-flight reached utilization_threshold × limit, or the scope rejected
// requests) → limit += increase. Congestion is handled by the shared guards
// (multiplicative decrease by aimd.decrease_factor).

type aimd struct{ cfg config.AIMDConfig }

func (a *aimd) Name() string            { return config.AlgorithmAIMD }
func (a *aimd) Baseline() time.Duration { return 0 }

func (a *aimd) Evaluate(in Input) Decision {
	sig := map[string]float64{"max_inflight": float64(in.W.MaxInFlight), "rejections": float64(in.W.Rejections)}
	utilized := float64(in.W.MaxInFlight) >= math.Ceil(in.Limit*a.cfg.UtilizationThreshold) || in.W.Rejections > 0
	switch {
	case !utilized:
		return Decision{Limit: in.Limit, Reason: ReasonHoldNoDemand, Signal: sig}
	case in.InCooldown:
		return Decision{Limit: in.Limit, Reason: ReasonHoldCooldown, Signal: sig}
	case in.HealthyStreak < a.cfg.IncreaseAfterWindows:
		return Decision{Limit: in.Limit, Reason: ReasonHoldStable, Signal: sig}
	}
	return Decision{Limit: in.Limit + float64(a.cfg.Increase), Reason: ReasonHeadroomIncrease, Signal: sig}
}

// ---- gradient ----------------------------------------------------------
//
// Based on Netflix concurrency-limits "Gradient2" (and TCP Vegas):
//
//	gradient = clamp(tolerance × baseline / short, min_gradient, 1)
//	target   = limit × gradient + √limit           (√limit = allowed queue)
//	new      = limit × (1 − smoothing) + target × smoothing
//
// short is the window's median upstream latency. baseline estimates the
// no-load latency: it follows decreases quickly (baseline_down_alpha) and
// drifts up slowly (baseline_up_alpha) only while short ≤ tolerance ×
// baseline, so queueing (which is what we want to detect) never inflates it.
// A large, permanent per-request slowdown is detected instead: during a run
// of consecutive reductions, if in-flight has fallen by ≥ 20 % since the run
// began while latency has not improved (≥ 97 % of its value at the start of
// the run), latency is not load-induced; the baseline is reset to the current
// latency rather than shrinking the limit towards min_limit
// (ReasonBaselineReset). If latency responds, the run is cleared.
// At equilibrium the limit settles where latency ≈ tolerance × baseline.

type gradient struct {
	cfg      config.GradientConfig
	baseline float64 // seconds
	// load-independence detection: state at the start of a run of decreases
	runActive     bool
	runShort      float64
	runInFlight   int64
	prevDecreased bool
}

func (g *gradient) Name() string            { return config.AlgorithmGradient }
func (g *gradient) Baseline() time.Duration { return time.Duration(g.baseline * float64(time.Second)) }

func (g *gradient) Evaluate(in Input) Decision {
	short := in.W.P50.Seconds()
	if short <= 0 {
		return Decision{Limit: in.Limit, Reason: ReasonHoldInsufficientData}
	}
	if g.baseline == 0 {
		g.baseline = short
	}
	// Load-independent latency shift: over a run of decreases, in-flight fell
	// substantially but latency did not respond.
	if g.runActive {
		switch {
		case !g.prevDecreased || short < 0.97*g.runShort:
			g.runActive = false // latency responded (or the run ended)
		case float64(in.W.MaxInFlight) <= 0.8*float64(g.runInFlight) && short > g.baseline*g.cfg.Tolerance:
			old := g.baseline
			g.baseline, g.runActive, g.prevDecreased = short, false, false
			return Decision{Limit: in.Limit, Reason: ReasonBaselineReset,
				Signal: map[string]float64{"old_baseline_ms": old * 1000, "new_baseline_ms": short * 1000,
					"run_start_inflight": float64(g.runInFlight), "max_inflight": float64(in.W.MaxInFlight)}}
		}
	}
	if short < g.baseline {
		g.baseline += (short - g.baseline) * g.cfg.BaselineDownAlpha
	} else if short <= g.baseline*g.cfg.Tolerance {
		g.baseline += (short - g.baseline) * g.cfg.BaselineUpAlpha
	}

	grad := math.Max(g.cfg.MinGradient, math.Min(1, g.cfg.Tolerance*g.baseline/short))
	queue := math.Sqrt(in.Limit)
	target := in.Limit*grad + queue
	next := in.Limit*(1-g.cfg.Smoothing) + target*g.cfg.Smoothing
	next = math.Min(next, in.Limit*(1+g.cfg.MaxIncreaseRatio))
	next = math.Max(next, in.Limit*g.cfg.MinGradient)
	sig := map[string]float64{"gradient": grad, "short_ms": short * 1000, "baseline_ms": g.baseline * 1000,
		"max_inflight": float64(in.W.MaxInFlight), "rejections": float64(in.W.Rejections)}

	appLimited := float64(in.W.MaxInFlight) < in.Limit/2 && in.W.Rejections == 0
	d := Decision{Limit: next, Signal: sig, Congested: grad < 1}
	switch {
	case next > in.Limit && appLimited:
		d.Limit, d.Reason = in.Limit, ReasonHoldNoDemand
	case next > in.Limit && in.InCooldown:
		d.Limit, d.Reason = in.Limit, ReasonHoldCooldown
	case next > in.Limit:
		d.Reason = ReasonGradientIncrease
	case next < in.Limit:
		d.Reason = ReasonGradientDecrease
	default:
		d.Reason = ReasonHoldStable
	}
	decreased := d.Limit < in.Limit
	if decreased && !g.runActive {
		g.runActive, g.runShort, g.runInFlight = true, short, in.W.MaxInFlight
	}
	g.prevDecreased = decreased
	return d
}
