package gateway

import (
	"net/http"
	"net/netip"
	"time"

	"flowshield/gateway/internal/admission"
	"flowshield/gateway/internal/config"
	"flowshield/gateway/internal/control"
	"flowshield/gateway/internal/queue"
)

// Workload is a workload group at runtime: its queue, optional concurrency
// scope, shared budgets, rate limits and long-lived policy.
type Workload struct {
	Name       string
	cfg        config.Workload
	Queue      *queue.Queue
	Limiter    *admission.Limiter // nil: no workload-level scope
	Controller *control.Controller
	Budgets    []budgetClaim // sorted by budget name
	Bucket     *admission.TokenBucket
	Clients    *admission.ClientLimiter
	Streams    *admission.Limiter // long-lived slots (nil: the gateway-wide stream limiter)
	LongLived  bool
	MaxStream  time.Duration
	Deadline   time.Duration
}

// Budget is a shared-resource concurrency budget.
type Budget struct {
	Name       string
	Limiter    *admission.Limiter
	Controller *control.Controller
}

type budgetClaim struct {
	B    *Budget
	Cost int64
}

// claims returns the ordered acquisition list of a request: route →
// workload → budgets (by name) → application (upstream). The order is fixed,
// so all-or-nothing acquisition with rollback cannot deadlock or leak.
func claims(rt *Route) []admission.Claim {
	wl := rt.Workload
	c := make([]admission.Claim, 0, 3+len(wl.Budgets))
	if rt.Limiter != nil {
		c = append(c, admission.Claim{L: rt.Limiter, N: 1})
	}
	if wl.Limiter != nil {
		c = append(c, admission.Claim{L: wl.Limiter, N: 1})
	}
	for _, b := range wl.Budgets {
		c = append(c, admission.Claim{L: b.B.Limiter, N: b.Cost})
	}
	return append(c, admission.Claim{L: rt.Upstream.Limiter, N: 1})
}

// clientKey derives the client identity used for per-client rate limits.
// Default: the client IP (the peer, or the forwarded client when the peer is a
// trusted proxy); IPv6 addresses are aggregated to their /64 so one host
// cannot rotate addresses to evade its limit. A configured identity header is
// believed only from a trusted proxy; otherwise the IP is used.
func (g *Gateway) clientKey(r *http.Request) string {
	if h := g.clientHeader; h != "" && g.trust.trusted(peerAddr(r.RemoteAddr)) {
		if v := r.Header.Get(h); v != "" && len(v) <= 256 {
			return "h:" + v
		}
	}
	ip := g.trust.clientIP(r)
	if ip.Is6() {
		if p, err := ip.Prefix(64); err == nil {
			return "6:" + p.Addr().String()
		}
	}
	if !ip.IsValid() {
		ip = netip.IPv4Unspecified()
	}
	return "4:" + ip.String()
}
