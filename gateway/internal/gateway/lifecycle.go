package gateway

// Request lifecycle (docs/architecture/12-traffic-management.md §6).
//
//	received → classified → [queued] → admitted → forwarded → completed
//	                 ↘          ↘          ↘           ↘
//	                  rejected / cancelled / timed_out / failed
//
// Every request ends in exactly one terminal state, which is counted once
// (flowshield_requests_terminal_total). Resource cleanup (permit release,
// breaker record, queue removal) is tied to the code paths that reach the
// terminal states, and tests check that nothing leaks for any of them.
type stage uint8

const (
	stReceived stage = iota
	stClassified
	stQueued
	stAdmitted
	stForwarded
	stCompleted
	stRejected
	stCancelled
	stTimedOut
	stFailed
)

var stageNames = [...]string{"received", "classified", "queued", "admitted", "forwarded",
	"completed", "rejected", "cancelled", "timed_out", "failed"}

func (s stage) String() string { return stageNames[s] }

func (s stage) terminal() bool { return s >= stCompleted }

// TerminalStates lists the terminal state label values.
func TerminalStates() []string { return stageNames[stCompleted:] }

func bits(ss ...stage) uint16 {
	var b uint16
	for _, s := range ss {
		b |= 1 << s
	}
	return b
}

var ends = bits(stRejected, stCancelled, stTimedOut)

// allowedNext[s] is the set of states reachable from s.
var allowedNext = [...]uint16{
	stReceived:   bits(stClassified),
	stClassified: bits(stQueued, stAdmitted) | ends,
	stQueued:     bits(stAdmitted) | ends,
	stAdmitted:   bits(stForwarded, stFailed) | ends,
	stForwarded:  bits(stCompleted, stFailed) | ends,
}

// to moves the request to the next state. An illegal transition is counted
// (and fails tests) but never panics the request path.
func (g *Gateway) to(st *reqState, next stage) {
	cur := st.stage
	if cur.terminal() || allowedNext[cur]&(1<<next) == 0 {
		g.metrics.LifecycleViolations.WithLabelValues(cur.String(), next.String()).Inc()
		if cur.terminal() {
			return // the first terminal state wins
		}
	}
	st.stage = next
	if next.terminal() {
		wl := ""
		if st.route != nil && st.route.Workload != nil {
			wl = st.route.Workload.Name
		}
		g.metrics.Terminal.WithLabelValues(st.route.Name, wl, next.String()).Inc()
	}
}
