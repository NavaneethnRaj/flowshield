package control

import (
	"sync"
	"time"
)

// Reason is a closed enumeration explaining a controller decision.
type Reason string

const (
	ReasonInitial              Reason = "initial"
	ReasonFixed                Reason = "fixed"
	ReasonHeadroomIncrease     Reason = "headroom_increase"       // AIMD: healthy and utilised
	ReasonLatencyTarget        Reason = "latency_target_exceeded" // absolute guard
	ReasonErrorRate            Reason = "error_rate_exceeded"
	ReasonTimeouts             Reason = "timeouts_observed"
	ReasonGradientIncrease     Reason = "gradient_increase"
	ReasonGradientDecrease     Reason = "gradient_decrease"
	ReasonBaselineReset        Reason = "baseline_reset_load_independent"
	ReasonHoldInsufficientData Reason = "hold_insufficient_samples"
	ReasonHoldNoDemand         Reason = "hold_insufficient_demand"
	ReasonHoldCooldown         Reason = "hold_cooldown"
	ReasonHoldStable           Reason = "hold_stable"
	ReasonHoldStale            Reason = "hold_stale_telemetry"
	ReasonIdleReset            Reason = "idle_reset"
	ReasonReconfigured         Reason = "reconfigured"
)

// Event records a decision that changed the limit (or, for ReasonInitial and
// ReasonReconfigured, set it).
type Event struct {
	At        time.Time          `json:"at"`
	Scope     string             `json:"scope"`
	Algorithm string             `json:"algorithm"`
	Mode      string             `json:"mode"`
	Old       int                `json:"old"`
	New       int                `json:"new"`
	Reason    Reason             `json:"reason"`
	Signal    map[string]float64 `json:"signal,omitempty"`
}

// eventRing keeps the most recent events (bounded).
type eventRing struct {
	mu   sync.Mutex
	buf  []Event
	next int
	n    int
}

func newEventRing(size int) *eventRing { return &eventRing{buf: make([]Event, size)} }

func (r *eventRing) add(e Event) {
	r.mu.Lock()
	r.buf[r.next] = e
	r.next = (r.next + 1) % len(r.buf)
	r.n = min(r.n+1, len(r.buf))
	r.mu.Unlock()
}

// recent returns events oldest first.
func (r *eventRing) recent() []Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Event, 0, r.n)
	for i := 0; i < r.n; i++ {
		out = append(out, r.buf[(r.next-r.n+i+len(r.buf))%len(r.buf)])
	}
	return out
}
