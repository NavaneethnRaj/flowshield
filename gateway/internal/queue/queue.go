// Package queue implements FlowShield's bounded admission queues and the
// scheduler that hands freed capacity to waiting requests.
//
// Design (docs/architecture/12-traffic-management.md, ADR-0015):
//   - One Scheduler per gateway; one bounded waiter Queue per workload, plus a
//     gateway-wide cap on the total number of waiters.
//   - Fast path: when nobody waits, admission is the lock-free AcquireClaims.
//     New arrivals never overtake waiters: while waiters exist, every
//     queueable request goes through the scheduler.
//   - Dispatch picks, among queue heads, the lowest effective priority level
//     (a waiter is promoted one level per aging interval it has waited: no
//     starvation), then the lowest stride pass (weighted fairness between
//     workloads of equal level), then the oldest. A head whose scopes are full
//     is skipped, so freed capacity is never left idle while another waiter
//     could use it.
//   - Every hand-off happens under the scheduler mutex: a waiter is either
//     granted (and owns the permit) or removed (and owns nothing). A grant that
//     races with cancellation or timeout is released immediately by the waiter;
//     the request is never forwarded.
//   - No request bodies are read while waiting: a waiter is a small struct.
package queue

import (
	"container/list"
	"context"
	"errors"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"flowshield/gateway/internal/admission"
)

var (
	ErrQueueFull    = errors.New("queue full")
	ErrQueueTimeout = errors.New("queue wait timeout")
	ErrNoWait       = errors.New("scope full and workload does not wait")
)

// Outcomes of a queued request (metric label values).
const (
	OutcomeGranted   = "granted"
	OutcomeTimeout   = "timeout"
	OutcomeDeadline  = "deadline"
	OutcomeCancelled = "cancelled"
	OutcomeOverflow  = "overflow"
	OutcomeRejected  = "rejected"
)

// Observer receives queue events (metrics). Called with the scheduler lock
// held for Enqueued; without it for Left. Must not block.
type Observer interface {
	Enqueued(queue string)
	Left(queue, outcome string, waited time.Duration)
}

// Config of one workload queue.
type Config struct {
	Name      string
	Level     int // 0 = highest priority
	Weight    int // fair-share weight among queues of equal level (>= 1)
	LIFO      bool
	MaxLength int // 0: the workload never waits
	MaxWait   time.Duration
}

// Scheduler owns every queue of a gateway.
type Scheduler struct {
	mu       sync.Mutex
	now      func() time.Time
	aging    time.Duration
	maxTotal int
	total    int
	waiting  atomic.Int64      // == total; read without the lock on the fast path
	queues   []*Queue          // queues that may hold waiters (active, or retired but not yet empty)
	byName   map[string]*Queue // active queues (configuration reloads look them up by name)
	vtime    float64           // stride virtual time: pass of the last grant
	obs      Observer
	// Starvation guard: every oldestEvery-th grant goes to the longest-waiting
	// request whatever its priority (0 disables). Aging alone does not prevent
	// starvation when the higher-priority queue is itself always backlogged:
	// its waiters age just as fast (measured in the Phase 4 priority benchmark).
	oldestEvery int
	grants      uint64
	closed      bool
	closeErr    error
}

// New creates a scheduler. maxTotal bounds the waiters of all queues together.
func New(maxTotal int, aging time.Duration, now func() time.Time, obs Observer) *Scheduler {
	if now == nil {
		now = time.Now
	}
	if aging <= 0 {
		aging = 100 * time.Millisecond
	}
	return &Scheduler{now: now, aging: aging, maxTotal: maxTotal, obs: obs, byName: map[string]*Queue{}}
}

// SetStarvationGuard makes every n-th grant go to the oldest waiter of any
// queue (n >= 2; 0 disables). Call before serving traffic.
func (s *Scheduler) SetStarvationGuard(n int) {
	s.mu.Lock()
	s.oldestEvery = n
	s.mu.Unlock()
}

// Queue is the waiter list of one workload.
//
// Its configuration can change on a configuration reload (Reconfigure), so
// it is held in an atomic pointer: the lock-free fast path reads it without
// the scheduler lock. A queue whose workload disappears from the
// configuration is retired: its remaining waiters are still dispatched, and
// it leaves the scheduler once empty.
type Queue struct {
	s       *Scheduler
	p       atomic.Pointer[params]
	pass    float64
	waiters list.List // front = oldest
	listed  bool      // in s.queues (guarded by s.mu)
	retired bool      // guarded by s.mu

	enqueued, granted, timedOut, cancelled, overflow, rejected atomic.Int64
}

type params struct {
	Config
	stride float64
}

func newParams(cfg Config) *params {
	if cfg.Weight < 1 {
		cfg.Weight = 1
	}
	return &params{Config: cfg, stride: 1 / float64(cfg.Weight)}
}

// NewQueue registers a queue, or — when an active or retired queue of the
// same name exists — reconfigures and returns that one, so its waiters and
// fair-share position survive a configuration reload.
func (s *Scheduler) NewQueue(cfg Config) *Queue {
	s.mu.Lock()
	defer s.mu.Unlock()
	q := s.byName[cfg.Name]
	if q == nil {
		for _, old := range s.queues {
			if old.retired && old.Name() == cfg.Name {
				q, old.retired = old, false
				break
			}
		}
	}
	if q == nil {
		q = &Queue{s: s}
	}
	q.p.Store(newParams(cfg))
	s.byName[cfg.Name] = q
	if !q.listed {
		s.queues = append(s.queues, q)
		q.listed = true
	}
	return q
}

// RetainOnly retires every active queue whose name is not in keep (a
// configuration reload removed its workload). Waiters already in a retired
// queue keep waiting and are dispatched normally.
func (s *Scheduler) RetainOnly(keep map[string]bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for name, q := range s.byName {
		if !keep[name] {
			delete(s.byName, name)
			q.retired = true
			s.unlistIfDoneLocked(q)
		}
	}
}

// unlistIfDoneLocked drops an empty retired queue from the dispatch list.
func (s *Scheduler) unlistIfDoneLocked(q *Queue) {
	if !q.retired || q.waiters.Len() > 0 || !q.listed {
		return
	}
	for i, x := range s.queues {
		if x == q {
			s.queues = append(s.queues[:i], s.queues[i+1:]...)
			break
		}
	}
	q.listed = false
}

func (q *Queue) cfg() *params   { return q.p.Load() }
func (q *Queue) Name() string   { return q.cfg().Name }
func (q *Queue) Config() Config { return q.cfg().Config }

// Waits reports whether requests of this queue may wait.
func (q *Queue) Waits() bool {
	if q == nil {
		return false
	}
	c := q.cfg()
	return c.MaxLength > 0 && c.MaxWait > 0
}

type waiter struct {
	q      *Queue
	claims []admission.Claim
	tag    any
	enq    time.Time
	el     *list.Element
	ready  chan struct{}
	permit *admission.Permit
	err    error
}

// Admit acquires every claim for a request of queue q, waiting up to the
// queue's max wait (and the context's deadline) when capacity is not free.
// tag identifies the request's upstream for RejectWhere.
//
// It returns a permit (whose release wakes the scheduler), or an error:
// ErrNoWait (with the full limiter) when the workload does not wait,
// ErrQueueFull, ErrQueueTimeout, ctx.Err() (cancelled or deadline), or the
// error given to RejectWhere / Close.
func (s *Scheduler) Admit(ctx context.Context, q *Queue, claims []admission.Claim, tag any) (p *admission.Permit, full *admission.Limiter, queued bool, err error) {
	p, full, err = s.admit(ctx, q, claims, tag, &queued)
	return p, full, queued, err
}

func (s *Scheduler) admit(ctx context.Context, q *Queue, claims []admission.Claim, tag any, queued *bool) (*admission.Permit, *admission.Limiter, error) {
	// Fast path: nobody waits, so taking capacity cannot overtake anyone.
	if s.waiting.Load() == 0 || !q.Waits() {
		p, full := admission.AcquireClaims(claims)
		if p != nil {
			p.OnRelease(s.Kick)
			return p, nil, nil
		}
		if !q.Waits() {
			return nil, full, ErrNoWait
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	w := &waiter{q: q, claims: claims, tag: tag, ready: make(chan struct{}, 1)}
	qc := q.cfg()

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, nil, s.closeErr
	}
	now := s.now()
	w.enq = now
	if q.waiters.Len() >= qc.MaxLength || s.total >= s.maxTotal {
		if !qc.LIFO || q.waiters.Len() == 0 {
			q.overflow.Add(1)
			s.mu.Unlock()
			if s.obs != nil {
				s.obs.Left(qc.Name, OutcomeOverflow, 0)
			}
			return nil, nil, ErrQueueFull
		}
		// LIFO: the oldest waiter (least remaining patience) makes room.
		old := q.waiters.Front().Value.(*waiter)
		s.removeLocked(old)
		old.err = ErrQueueFull
		old.ready <- struct{}{}
		q.overflow.Add(1)
	}
	if q.waiters.Len() == 0 && q.pass < s.vtime {
		q.pass = s.vtime // no banked credit from idle time
	}
	w.el = q.waiters.PushBack(w)
	if !q.listed { // a retired queue that had emptied: a late request from the old configuration
		s.queues = append(s.queues, q)
		q.listed = true
	}
	*queued = true
	s.total++
	s.waiting.Add(1)
	q.enqueued.Add(1)
	if s.obs != nil {
		s.obs.Enqueued(qc.Name)
	}
	s.dispatchLocked(now)
	s.mu.Unlock()

	wait := qc.MaxWait
	timer := time.NewTimer(wait)
	defer timer.Stop()
	var cause error
	select {
	case <-w.ready:
		return s.collect(w)
	case <-ctx.Done():
		cause = ctx.Err()
	case <-timer.C:
		cause = ErrQueueTimeout
	}

	s.mu.Lock()
	if w.el != nil { // still queued: leave without owning anything
		s.removeLocked(w)
		s.mu.Unlock()
		outcome := OutcomeTimeout
		switch {
		case errors.Is(cause, context.DeadlineExceeded):
			outcome = OutcomeDeadline
			q.timedOut.Add(1)
		case errors.Is(cause, context.Canceled):
			outcome = OutcomeCancelled
			q.cancelled.Add(1)
		default:
			q.timedOut.Add(1)
		}
		if s.obs != nil {
			s.obs.Left(qc.Name, outcome, s.now().Sub(w.enq))
		}
		return nil, nil, cause
	}
	s.mu.Unlock()
	// Lost the race: the scheduler granted (or rejected) us concurrently.
	<-w.ready
	p, full, err := s.collect(w)
	if p != nil {
		p.Release() // never forwarded; capacity goes to the next waiter
		q.cancelled.Add(1)
		return nil, nil, cause
	}
	return p, full, err
}

func (s *Scheduler) collect(w *waiter) (*admission.Permit, *admission.Limiter, error) {
	if w.err != nil {
		return nil, nil, w.err
	}
	return w.permit, nil, nil
}

// removeLocked unlinks a waiter. Caller holds s.mu.
func (s *Scheduler) removeLocked(w *waiter) {
	w.q.waiters.Remove(w.el)
	w.el = nil
	s.total--
	s.waiting.Add(-1)
	s.unlistIfDoneLocked(w.q)
}

// Kick hands freed capacity to waiters. Cheap when nobody waits.
func (s *Scheduler) Kick() {
	if s.waiting.Load() == 0 {
		return
	}
	s.mu.Lock()
	s.dispatchLocked(s.now())
	s.mu.Unlock()
}

type candidate struct {
	w      *waiter
	level  int
	pass   float64
	oldest time.Time // the queue's oldest waiter
}

// dispatchLocked grants capacity while some queue head can take it.
func (s *Scheduler) dispatchLocked(now time.Time) {
	if s.total == 0 {
		return
	}
	cands := make([]candidate, 0, len(s.queues))
	for {
		cands = cands[:0]
		for _, q := range s.queues {
			if q.waiters.Len() == 0 {
				continue
			}
			qc := q.cfg()
			var w *waiter
			if qc.LIFO {
				w = q.waiters.Back().Value.(*waiter)
			} else {
				w = q.waiters.Front().Value.(*waiter)
			}
			// Aging: promoted one level per aging interval waited (by the oldest waiter).
			oldest := q.waiters.Front().Value.(*waiter)
			level := qc.Level - int(now.Sub(oldest.enq)/s.aging)
			if level < 0 {
				level = 0
			}
			cands = append(cands, candidate{w: w, level: level, pass: q.pass, oldest: oldest.enq})
		}
		if len(cands) == 0 {
			return
		}
		if s.oldestEvery > 0 && s.grants%uint64(s.oldestEvery) == uint64(s.oldestEvery-1) {
			sort.Slice(cands, func(i, j int) bool { return cands[i].oldest.Before(cands[j].oldest) })
		} else {
			sort.Slice(cands, func(i, j int) bool {
				a, b := cands[i], cands[j]
				if a.level != b.level {
					return a.level < b.level
				}
				if a.pass != b.pass {
					return a.pass < b.pass
				}
				return a.w.enq.Before(b.w.enq)
			})
		}
		granted := false
		for _, c := range cands {
			p, _ := admission.AcquireClaims(c.w.claims)
			if p == nil {
				continue
			}
			p.OnRelease(s.Kick)
			q := c.w.q
			qc := q.cfg()
			s.removeLocked(c.w)
			c.w.permit = p
			s.vtime = q.pass
			q.pass += qc.stride
			q.granted.Add(1)
			s.grants++
			c.w.ready <- struct{}{}
			if s.obs != nil {
				// Observer is non-blocking (atomic metrics).
				s.obs.Left(qc.Name, OutcomeGranted, now.Sub(c.w.enq))
			}
			granted = true
			break
		}
		if !granted {
			return
		}
	}
}

// RejectWhere removes every waiter whose tag matches and fails it with err
// (for example, when the upstream's circuit opens).
func (s *Scheduler) RejectWhere(match func(tag any) bool, err error) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, q := range append([]*Queue(nil), s.queues...) { // removeLocked may unlist a retired queue
		for el := q.waiters.Front(); el != nil; {
			next := el.Next()
			w := el.Value.(*waiter)
			if match(w.tag) {
				s.removeLocked(w)
				w.err = err
				w.ready <- struct{}{}
				q.rejected.Add(1)
				if s.obs != nil {
					s.obs.Left(q.Name(), OutcomeRejected, s.now().Sub(w.enq))
				}
				n++
			}
			el = next
		}
	}
	return n
}

// Close rejects every waiter with err and every later Admit that would wait (shutdown).
func (s *Scheduler) Close(err error) {
	s.mu.Lock()
	s.closed, s.closeErr = true, err
	s.mu.Unlock()
	s.RejectWhere(func(any) bool { return true }, err)
}

// Waiting returns the number of waiters of all queues.
func (s *Scheduler) Waiting() int64 { return s.waiting.Load() }

// Stats is a queue snapshot for the admin API.
type Stats struct {
	Name      string `json:"name"`
	Level     int    `json:"priority_level"`
	Weight    int    `json:"weight"`
	Strategy  string `json:"strategy"`
	Length    int    `json:"length"`
	MaxLength int    `json:"max_length"`
	MaxWaitMS int64  `json:"max_wait_ms"`
	Enqueued  int64  `json:"enqueued"`
	Granted   int64  `json:"granted"`
	TimedOut  int64  `json:"timed_out"`
	Cancelled int64  `json:"cancelled"`
	Overflow  int64  `json:"overflow"`
	Rejected  int64  `json:"rejected"`
	Retired   bool   `json:"retired,omitempty"` // removed by a reload; still dispatching its waiters
}

// Stats returns a snapshot of every queue.
func (s *Scheduler) Stats() []Stats {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Stats, 0, len(s.queues))
	for _, q := range s.queues {
		qc := q.cfg()
		st := "fifo"
		if qc.LIFO {
			st = "lifo"
		}
		out = append(out, Stats{Name: qc.Name, Level: qc.Level, Weight: qc.Weight, Strategy: st,
			Length: q.waiters.Len(), MaxLength: qc.MaxLength, MaxWaitMS: qc.MaxWait.Milliseconds(),
			Enqueued: q.enqueued.Load(), Granted: q.granted.Load(), TimedOut: q.timedOut.Load(),
			Cancelled: q.cancelled.Load(), Overflow: q.overflow.Load(), Rejected: q.rejected.Load(), Retired: q.retired})
	}
	return out
}

// Len returns the queue's current length.
func (q *Queue) Len() int {
	q.s.mu.Lock()
	defer q.s.mu.Unlock()
	return q.waiters.Len()
}
