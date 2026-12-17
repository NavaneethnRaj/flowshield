package gateway

import (
	"encoding/json"
	"net/http"
	"time"

	"flowshield/gateway/internal/circuit"
	"flowshield/gateway/internal/queue"
	"flowshield/gateway/internal/telemetry"
)

// circuitChanged returns the breaker callback of upstream u: metrics, a log
// line, and — when the circuit opens — rejection of the requests waiting for
// that upstream (they would otherwise wait out max_wait for nothing).
// Called with the breaker lock held; the scheduler never calls breakers, so
// taking its lock here cannot deadlock.
func (g *Gateway) circuitChanged(upstream string) func(circuit.Event) {
	return func(e circuit.Event) {
		g.metrics.CircuitTransitions.WithLabelValues(e.Name, e.From, e.To, e.Reason).Inc()
		g.log.Warn("circuit state changed", "upstream", e.Name, "from", e.From, "to", e.To, "reason", e.Reason,
			"window_requests", e.Requests, "window_failures", e.Failures)
		if e.To == circuit.Open.String() {
			if n := g.sched.RejectWhere(func(tag any) bool { return tag == upstream }, errCircuitOpen); n > 0 {
				g.log.Warn("queued requests rejected: circuit open", "upstream", e.Name, "count", n)
			}
		}
	}
}

// queueObserver adapts scheduler events to metrics (atomic, non-blocking).
type queueObserver Gateway

func (o *queueObserver) Enqueued(q string) {
	o.metrics.QueueEvents.WithLabelValues(q, "enqueued").Inc()
}

func (o *queueObserver) Left(q, outcome string, waited time.Duration) {
	o.metrics.QueueEvents.WithLabelValues(q, outcome).Inc()
	if outcome != queue.OutcomeOverflow {
		o.metrics.QueueWait.WithLabelValues(q, outcome).Observe(waited.Seconds())
	}
}

func (g *Gateway) queueStats() []telemetry.QueueStat {
	st := g.sched.Stats()
	out := make([]telemetry.QueueStat, 0, len(st))
	for _, s := range st {
		out = append(out, telemetry.QueueStat{Name: s.Name, Length: s.Length, MaxLength: s.MaxLength})
	}
	return out
}

func (g *Gateway) circuitStats() []telemetry.CircuitStat {
	var out []telemetry.CircuitStat
	sn := g.active.Load()
	if sn == nil {
		return nil
	}
	for _, u := range sn.upstreams {
		if u.Breaker != nil {
			out = append(out, telemetry.CircuitStat{Name: u.Name, State: int(u.Breaker.State())})
		}
	}
	return out
}

func (g *Gateway) clientStats() []telemetry.ClientTableStat {
	sn := g.active.Load()
	if sn == nil {
		return nil
	}
	out := make([]telemetry.ClientTableStat, 0, len(sn.clientTables))
	for _, wl := range sn.clientTables {
		c := wl.Clients
		out = append(out, telemetry.ClientTableStat{Workload: wl.Name, Tracked: c.Len(), Capacity: c.Capacity(),
			Evictions: c.Evictions(), Expired: c.Expired()})
	}
	return out
}

// ---- admin endpoints -----------------------------------------------------------

func writeAdminJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// queuesStatus: GET /queues.
func (g *Gateway) queuesStatus(w http.ResponseWriter, _ *http.Request) {
	writeAdminJSON(w, http.StatusOK, map[string]any{"waiting": g.sched.Waiting(),
		"max_total": g.cfg.Limits.Queue.MaxTotal, "queues": g.sched.Stats()})
}

// circuitsStatus: GET /circuits.
func (g *Gateway) circuitsStatus(w http.ResponseWriter, _ *http.Request) {
	out := []circuit.Snapshot{}
	for _, u := range g.upstreamsNow() {
		if u.Breaker != nil {
			out = append(out, u.Breaker.Snapshot())
		}
	}
	writeAdminJSON(w, http.StatusOK, out)
}

// circuitControl: POST /circuits/{upstream}/reset and /open. Mutating admin
// endpoints exist only when an admin token is configured (requireToken has
// then authenticated the caller); without a token they are refused.
func (g *Gateway) circuitControl(action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if g.cfg.Admin.Token == "" {
			writeAdminJSON(w, http.StatusForbidden, map[string]string{"error": "admin_token_required"})
			return
		}
		name := r.PathValue("upstream")
		for _, u := range g.upstreamsNow() {
			if u.Name != name || u.Breaker == nil {
				continue
			}
			switch action {
			case "reset":
				u.Breaker.Reset()
			case "open":
				u.Breaker.ForceOpen()
			}
			g.log.Warn("circuit changed by operator", "upstream", name, "action", action)
			writeAdminJSON(w, http.StatusOK, u.Breaker.Snapshot())
			return
		}
		writeAdminJSON(w, http.StatusNotFound, map[string]string{"error": "unknown_circuit"})
	}
}

// upstreamsNow returns the active configuration's upstreams.
func (g *Gateway) upstreamsNow() []*Upstream {
	if sn := g.active.Load(); sn != nil {
		return sn.upstreams
	}
	return nil
}
