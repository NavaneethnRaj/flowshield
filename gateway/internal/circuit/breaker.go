// Package circuit implements a per-upstream circuit breaker with closed, open
// and half-open states. Only upstream failures are recorded; the gateway's
// own load shedding and client cancellations never count (they are not
// evidence that the upstream is broken).
package circuit

import (
	"sync"
	"sync/atomic"
	"time"
)

// State of a breaker.
type State int32

const (
	Closed State = iota
	Open
	HalfOpen
)

func (s State) String() string {
	switch s {
	case Open:
		return "open"
	case HalfOpen:
		return "half_open"
	}
	return "closed"
}

// Outcome of a request admitted through the breaker.
type Outcome int

const (
	Success Outcome = iota
	Failure         // upstream failure: configured 5xx status, timeout, connect/protocol error
	Ignore          // not evidence about the upstream (client cancel, client error, gateway rejection)
)

// Transition reasons (closed enumeration).
const (
	ReasonFailureRatio    = "failure_ratio_exceeded"
	ReasonOpenElapsed     = "open_duration_elapsed"
	ReasonTrialFailed     = "half_open_trial_failed"
	ReasonTrialsSucceeded = "half_open_trials_succeeded"
	ReasonManualReset     = "manual_reset"
	ReasonManualOpen      = "manual_open"
)

// Config of a breaker. Window is split into 10 buckets.
type Config struct {
	Window           time.Duration
	MinRequests      int
	FailureRatio     float64
	OpenDuration     time.Duration
	HalfOpenRequests int
}

// Event describes a state change.
type Event struct {
	Name     string    `json:"name"`
	From     string    `json:"from"`
	To       string    `json:"to"`
	Reason   string    `json:"reason"`
	At       time.Time `json:"at"`
	Requests int       `json:"window_requests"`
	Failures int       `json:"window_failures"`
}

const nBuckets = 10

type bucket struct {
	idx        int64
	succ, fail int
}

// Breaker is safe for concurrent use.
type Breaker struct {
	name     string
	cfg      Config
	bucketNs int64
	now      func() time.Time
	onChange func(Event)

	state      atomic.Int32 // fast-path read
	mu         sync.Mutex
	gen        uint64 // incremented on every transition; stale trial results are ignored
	buckets    [nBuckets]bucket
	openedAt   time.Time
	forced     bool // manually opened: stays open until reset
	trials     int  // half-open requests admitted in this generation
	trialOK    int
	trialsLive int
	last       Event
}

// New creates a closed breaker. onChange (may be nil) is called with the
// breaker lock held and must not block or call back into the breaker.
func New(name string, cfg Config, now func() time.Time, onChange func(Event)) *Breaker {
	if now == nil {
		now = time.Now
	}
	if cfg.HalfOpenRequests < 1 {
		cfg.HalfOpenRequests = 1
	}
	b := &Breaker{name: name, cfg: cfg, now: now, onChange: onChange, bucketNs: int64(cfg.Window) / nBuckets}
	if b.bucketNs < 1 {
		b.bucketNs = 1
	}
	return b
}

// Ticket is returned by Allow and passed back to Record.
type Ticket struct {
	gen   uint64
	trial bool
}

// Trial reports whether the request is a half-open trial.
func (t Ticket) Trial() bool { return t.trial }

// Allow decides whether a request may proceed. When it may not, it returns
// the time until the breaker will try again (Retry-After).
func (b *Breaker) Allow() (Ticket, bool, time.Duration) {
	if State(b.state.Load()) == Closed {
		return Ticket{}, true, 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	switch State(b.state.Load()) {
	case Closed:
		return Ticket{gen: b.gen}, true, 0
	case Open:
		if b.forced {
			return Ticket{}, false, b.cfg.OpenDuration
		}
		if rem := b.openedAt.Add(b.cfg.OpenDuration).Sub(now); rem > 0 {
			return Ticket{}, false, rem
		}
		b.transition(HalfOpen, ReasonOpenElapsed, now)
		fallthrough
	default: // half-open
		if b.trials >= b.cfg.HalfOpenRequests {
			return Ticket{}, false, b.cfg.OpenDuration
		}
		b.trials++
		b.trialsLive++
		return Ticket{gen: b.gen, trial: true}, true, 0
	}
}

// Record reports the outcome of a request admitted by Allow.
func (b *Breaker) Record(t Ticket, o Outcome) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	if t.trial {
		if t.gen != b.gen || State(b.state.Load()) != HalfOpen {
			return // the breaker moved on (e.g. manual reset); stale trial
		}
		b.trialsLive--
		switch o {
		case Failure:
			b.transition(Open, ReasonTrialFailed, now)
		case Success:
			b.trialOK++
			if b.trialOK >= b.cfg.HalfOpenRequests {
				b.transition(Closed, ReasonTrialsSucceeded, now)
			}
		default: // the trial told us nothing: let another request try
			b.trials--
		}
		return
	}
	if State(b.state.Load()) != Closed || o == Ignore {
		return // requests admitted before the breaker opened
	}
	idx := now.UnixNano() / b.bucketNs
	bk := &b.buckets[idx%nBuckets]
	if bk.idx != idx {
		*bk = bucket{idx: idx}
	}
	if o == Failure {
		bk.fail++
	} else {
		bk.succ++
	}
	if o != Failure {
		return
	}
	total, fails := b.windowLocked(idx)
	if total >= b.cfg.MinRequests && float64(fails) >= b.cfg.FailureRatio*float64(total) {
		b.transition(Open, ReasonFailureRatio, now)
	}
}

func (b *Breaker) windowLocked(idx int64) (total, fails int) {
	for i := range b.buckets {
		bk := &b.buckets[i]
		if bk.idx > idx-nBuckets && bk.idx <= idx {
			total += bk.succ + bk.fail
			fails += bk.fail
		}
	}
	return
}

// transition changes state. Caller holds b.mu.
func (b *Breaker) transition(to State, reason string, now time.Time) {
	from := State(b.state.Load())
	total, fails := b.windowLocked(now.UnixNano() / b.bucketNs)
	b.gen++
	b.trials, b.trialOK, b.trialsLive = 0, 0, 0
	switch to {
	case Open:
		b.openedAt = now
	case Closed:
		b.buckets = [nBuckets]bucket{}
		b.forced = false
	}
	b.state.Store(int32(to))
	b.last = Event{Name: b.name, From: from.String(), To: to.String(), Reason: reason, At: now,
		Requests: total, Failures: fails}
	if b.onChange != nil {
		b.onChange(b.last)
	}
}

// Reset closes the breaker (manual control).
func (b *Breaker) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.transition(Closed, ReasonManualReset, b.now())
}

// ForceOpen opens the breaker until Reset (manual control).
func (b *Breaker) ForceOpen() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.transition(Open, ReasonManualOpen, b.now())
	b.forced = true
}

// State returns the current state.
func (b *Breaker) State() State { return State(b.state.Load()) }

// Name returns the breaker name (the upstream).
func (b *Breaker) Name() string { return b.name }

// Snapshot is the breaker state for the admin API.
type Snapshot struct {
	Name           string  `json:"name"`
	State          string  `json:"state"`
	Forced         bool    `json:"forced_open"`
	WindowRequests int     `json:"window_requests"`
	WindowFailures int     `json:"window_failures"`
	OpenRemainingS float64 `json:"open_remaining_seconds,omitempty"`
	TrialsAdmitted int     `json:"half_open_trials_admitted"`
	TrialsOK       int     `json:"half_open_trials_succeeded"`
	Last           *Event  `json:"last_transition,omitempty"`
	Config         struct {
		WindowS          float64 `json:"window_seconds"`
		MinRequests      int     `json:"min_requests"`
		FailureRatio     float64 `json:"failure_ratio"`
		OpenDurationS    float64 `json:"open_duration_seconds"`
		HalfOpenRequests int     `json:"half_open_requests"`
	} `json:"config"`
}

func (b *Breaker) Snapshot() Snapshot {
	b.mu.Lock()
	defer b.mu.Unlock()
	now := b.now()
	st := State(b.state.Load())
	s := Snapshot{Name: b.name, State: st.String(), Forced: b.forced, TrialsAdmitted: b.trials, TrialsOK: b.trialOK}
	s.WindowRequests, s.WindowFailures = b.windowLocked(now.UnixNano() / b.bucketNs)
	if st == Open && !b.forced {
		if rem := b.openedAt.Add(b.cfg.OpenDuration).Sub(now); rem > 0 {
			s.OpenRemainingS = rem.Seconds()
		}
	}
	if !b.last.At.IsZero() {
		e := b.last
		s.Last = &e
	}
	s.Config.WindowS, s.Config.MinRequests, s.Config.FailureRatio = b.cfg.Window.Seconds(), b.cfg.MinRequests, b.cfg.FailureRatio
	s.Config.OpenDurationS, s.Config.HalfOpenRequests = b.cfg.OpenDuration.Seconds(), b.cfg.HalfOpenRequests
	return s
}
