package control

import (
	"time"
)

// Confidence of a capacity estimate.
type Confidence string

const (
	ConfidenceNone   Confidence = "none"   // not enough samples
	ConfidenceLow    Confidence = "low"    // few healthy windows, or telemetry is stale
	ConfidenceMedium Confidence = "medium" // healthy evidence, but no congestion observed: a lower bound only
	ConfidenceHigh   Confidence = "high"   // healthy evidence and congestion observed within the horizon
)

// Estimate is a passive, evidence-based view of the upstream's capacity for
// the traffic that was actually observed. It is never a claim about
// unobserved capacity: when no congestion has been seen, Kind is
// "lower_bound" (the upstream handled at least this much).
type Estimate struct {
	Kind              string        `json:"kind"` // "none" | "lower_bound" | "estimate"
	SafeConcurrency   int64         `json:"safe_concurrency"`
	PeakGoodputRPS    float64       `json:"peak_goodput_rps"`
	BaselineLatency   time.Duration `json:"baseline_latency_ns"`
	LittleConcurrency float64       `json:"little_concurrency"` // peak goodput × baseline latency (Little's law)
	HealthyWindows    int           `json:"healthy_windows"`
	CongestedWindows  int           `json:"congested_windows"`
	SamplesInHorizon  int           `json:"samples_in_horizon"`
	Confidence        Confidence    `json:"confidence"`
	LastSampleAge     time.Duration `json:"last_sample_age_ns"`
	Stale             bool          `json:"stale"`
}

type windowSummary struct {
	end         time.Time
	healthy     bool
	congested   bool
	maxInFlight int64
	goodput     float64
	samples     int
	p50         time.Duration
}

// estimator keeps a bounded history of window summaries (the horizon).
type estimator struct {
	horizon time.Duration
	hist    []windowSummary // ring buffer
	next    int
	full    bool
}

const estimatorWindows = 256

func newEstimator(horizon time.Duration) *estimator {
	return &estimator{horizon: horizon, hist: make([]windowSummary, estimatorWindows)}
}

func (e *estimator) observe(s windowSummary) {
	e.hist[e.next] = s
	e.next = (e.next + 1) % len(e.hist)
	if e.next == 0 {
		e.full = true
	}
}

func (e *estimator) estimate(now time.Time, baseline time.Duration, minSamples int, lastSample time.Time, stale bool) Estimate {
	est := Estimate{Kind: "none", Confidence: ConfidenceNone, BaselineLatency: baseline, Stale: stale}
	if !lastSample.IsZero() {
		est.LastSampleAge = now.Sub(lastSample)
	}
	n := e.next
	if e.full {
		n = len(e.hist)
	}
	for i := 0; i < n; i++ {
		s := e.hist[i]
		if now.Sub(s.end) > e.horizon {
			continue
		}
		est.SamplesInHorizon += s.samples
		if s.congested {
			est.CongestedWindows++
		}
		if s.healthy {
			est.HealthyWindows++
			est.SafeConcurrency = max(est.SafeConcurrency, s.maxInFlight)
			est.PeakGoodputRPS = max(est.PeakGoodputRPS, s.goodput)
		}
	}
	if baseline == 0 { // algorithms without a baseline: lowest healthy median in the horizon
		for i := 0; i < n; i++ {
			s := e.hist[i]
			if s.healthy && now.Sub(s.end) <= e.horizon && s.p50 > 0 && (baseline == 0 || s.p50 < baseline) {
				baseline = s.p50
			}
		}
		est.BaselineLatency = baseline
	}
	est.LittleConcurrency = est.PeakGoodputRPS * baseline.Seconds()
	switch {
	case est.SamplesInHorizon < minSamples || est.HealthyWindows == 0:
		return est
	case est.CongestedWindows > 0:
		est.Kind = "estimate"
	default:
		est.Kind = "lower_bound"
	}
	switch {
	case stale || est.HealthyWindows < 5:
		est.Confidence = ConfidenceLow
	case est.CongestedWindows == 0:
		est.Confidence = ConfidenceMedium
	default:
		est.Confidence = ConfidenceHigh
	}
	return est
}
