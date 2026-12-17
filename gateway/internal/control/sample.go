// Package control implements per-scope concurrency controllers: fixed, AIMD
// and gradient algorithms, passive capacity estimation, observe/protect modes,
// and explainable decisions (docs/architecture/11-adaptive-concurrency.md).
//
// Controllers are deterministic state machines driven by outcome samples and
// an injected clock. They perform no I/O and hold their mutex only briefly.
package control

import (
	"math"
	"slices"
	"time"
)

// Outcome classifies a completed upstream exchange for congestion control.
// Gateway rejections are never samples (they say nothing about the upstream);
// they are reported separately via Controller.OnReject as demand evidence.
type Outcome int

const (
	Success       Outcome = iota // upstream answered < 500
	UpstreamError                // upstream 5xx, connect, TLS or protocol failure
	Timeout                      // no upstream response within the gateway's deadline
	Ignored                      // e.g. client cancelled: no reliable signal
)

// Sample is one completed request. RTT is measured from dispatch to the
// upstream response headers, so gateway-internal time (validation, admission,
// any future queueing) is excluded from congestion estimation.
type Sample struct {
	RTT      time.Duration
	InFlight int64 // scope in-flight count when the request was admitted (incl. itself)
	Outcome  Outcome
}

// maxWindowLatencies bounds the latency samples kept per window (memory bound).
// Beyond it, counts stay exact but percentiles use the first N samples.
const maxWindowLatencies = 4096

// window accumulates samples until it is evaluated.
type window struct {
	start       time.Time
	samples     int
	successes   int
	errors      int
	timeouts    int
	ignored     int
	rejections  int
	maxInFlight int64
	latencies   []time.Duration // successful requests only
}

func (w *window) reset(now time.Time) {
	*w = window{start: now, latencies: w.latencies[:0]}
}

func (w *window) add(s Sample) {
	if s.InFlight > w.maxInFlight {
		w.maxInFlight = s.InFlight
	}
	switch s.Outcome {
	case Ignored:
		w.ignored++
		return
	case Success:
		w.successes++
		if len(w.latencies) < maxWindowLatencies {
			w.latencies = append(w.latencies, s.RTT)
		}
	case UpstreamError:
		w.errors++
	case Timeout:
		w.timeouts++
	}
	w.samples++
}

// WindowStats is the evaluated summary of a window.
type WindowStats struct {
	Start, End  time.Time
	Samples     int
	Successes   int
	Errors      int
	Timeouts    int
	Rejections  int // gateway rejections by this scope (demand evidence only)
	MaxInFlight int64
	P50         time.Duration
	PX          time.Duration // configured percentile
	ErrorRatio  float64       // (errors + timeouts) / samples
	Goodput     float64       // successes within the latency target per second
	Throughput  float64       // samples per second
	Limit       int           // enforced/advised limit during the window
}

func (w *window) stats(end time.Time, pct float64, target time.Duration, limit int) WindowStats {
	st := WindowStats{Start: w.start, End: end, Samples: w.samples, Successes: w.successes, Errors: w.errors,
		Timeouts: w.timeouts, Rejections: w.rejections, MaxInFlight: w.maxInFlight, Limit: limit}
	if w.samples > 0 {
		st.ErrorRatio = float64(w.errors+w.timeouts) / float64(w.samples)
	}
	slices.Sort(w.latencies)
	st.P50 = quantile(w.latencies, 0.5)
	st.PX = quantile(w.latencies, pct)
	good := 0
	for _, l := range w.latencies {
		if l <= target {
			good++
		}
	}
	if d := end.Sub(w.start).Seconds(); d > 0 {
		st.Goodput = float64(good) / d
		st.Throughput = float64(w.samples) / d
	}
	return st
}

func quantile(sorted []time.Duration, q float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	i := int(math.Ceil(q*float64(len(sorted)))) - 1
	return sorted[max(0, min(len(sorted)-1, i))]
}
