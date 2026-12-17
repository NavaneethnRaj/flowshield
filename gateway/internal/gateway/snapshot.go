package gateway

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"time"

	"flowshield/gateway/internal/admission"
	"flowshield/gateway/internal/circuit"
	"flowshield/gateway/internal/config"
	"flowshield/gateway/internal/control"
	"flowshield/gateway/internal/queue"
)

// snapshot is everything the request path derives from the routing
// configuration. It is immutable once installed: a reload builds a new
// snapshot off the request path and swaps one pointer (Gateway.active), so a
// request sees either the old or the new configuration, never a mix.
// In-flight and queued requests keep the objects they already hold.
//
// Admission state is carried across reloads by identity (scope name):
// limiters (in-flight accounting — a reload never doubles capacity),
// controllers (learned limits; reconfigured, clamped, when their settings
// change), circuit breakers, token buckets, per-client tables, queues and
// upstream connection pools are reused when their identity and the settings
// they depend on are unchanged (ADR-0017).
type snapshot struct {
	cfg         *config.Config // effective configuration (local + remote routing)
	upstreams   []*Upstream
	routes      []*Route
	classifier  *classifier
	workloads   []*Workload
	budgets     []*Budget
	controllers []*control.Controller
	byLimiter   map[*admission.Limiter]*control.Controller
	// clientTables: workloads with a per-client rate limit.
	clientTables []*Workload
	limiters     []*admission.Limiter
	reuse        map[string]reusable
}

// reusable is a runtime object a later snapshot may take over when its key
// matches and its spec (the settings it was built from) is equal.
type reusable struct {
	spec string
	obj  any
}

// builder assembles a snapshot, reusing objects of the previous one.
type builder struct {
	g    *Gateway
	prev map[string]reusable
	next *snapshot
}

func specOf(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// take returns the previous object for key when its spec matches, else nil.
// The object (or its replacement, via put) is registered for the next reload.
func (b *builder) take(key string, spec any) any {
	sp := specOf(spec)
	if r, ok := b.prev[key]; ok && r.spec == sp {
		b.next.reuse[key] = r
		return r.obj
	}
	return nil
}

func (b *builder) put(key string, spec any, obj any) {
	b.next.reuse[key] = reusable{spec: specOf(spec), obj: obj}
}

// limiter returns the scope's limiter, reused by name; the caller (or its
// controller) sets the limit.
func (b *builder) limiter(name string, limit int) *admission.Limiter {
	if l, ok := b.take("limiter:"+name, nil).(*admission.Limiter); ok {
		if limit > 0 {
			l.SetLimit(limit)
		}
		b.next.limiters = append(b.next.limiters, l)
		return l
	}
	l := admission.NewLimiter(name, max(limit, 1))
	b.put("limiter:"+name, nil, l)
	b.next.limiters = append(b.next.limiters, l)
	return l
}

// controller returns the scope's controller. A kept scope keeps its
// controller and learned state; changed settings are applied with
// Reconfigure (limit clamped to the new bounds, event "reconfigured").
func (b *builder) controller(l *admission.Limiter, cc config.ConcurrencyConfig) *control.Controller {
	key := "controller:" + l.Name()
	var c *control.Controller
	if r, ok := b.prev[key]; ok {
		c = r.obj.(*control.Controller)
		if !reflect.DeepEqual(c.Config(), cc) {
			c.Reconfigure(cc)
		}
	} else {
		c = control.New(l.Name(), cc, l, nil, (*observer)(b.g))
	}
	b.put(key, nil, c)
	b.next.controllers = append(b.next.controllers, c)
	b.next.byLimiter[l] = c
	return c
}

func (b *builder) bucket(name string, rl *config.RateLimitConfig) *admission.TokenBucket {
	if rl == nil || rl.RPS <= 0 {
		return nil
	}
	key := "bucket:" + name
	if tb, ok := b.take(key, rl).(*admission.TokenBucket); ok {
		return tb
	}
	tb := admission.NewTokenBucket(name, rl.RPS, rl.Burst, nil)
	b.put(key, rl, tb)
	return tb
}

type transportSpec struct {
	URL                                          string
	Dial, TLSHandshake, ResponseHeader, IdleConn time.Duration
	MaxIdle, MaxLimit                            int
	CAFile, ServerName                           string
	Insecure                                     bool
}

// build creates a snapshot for cfg. prev may be nil (first configuration).
func (g *Gateway) build(cfg *config.Config, prev *snapshot) (*snapshot, error) {
	b := &builder{g: g, next: &snapshot{cfg: cfg, byLimiter: map[*admission.Limiter]*control.Controller{},
		reuse: map[string]reusable{}}}
	if prev != nil {
		b.prev = prev.reuse
	}
	sn := b.next

	byName := map[string]*Upstream{}
	for i, uc := range cfg.Upstreams {
		target, err := url.Parse(uc.URL)
		if err != nil {
			return nil, err
		}
		cc := cfg.UpstreamConcurrency(i)
		ts := transportSpec{URL: uc.URL, Dial: uc.DialTimeout, TLSHandshake: uc.TLSHandshakeTimeout,
			ResponseHeader: uc.ResponseHeaderTimeout, IdleConn: uc.IdleConnTimeout, MaxIdle: uc.MaxIdleConnsPerHost,
			MaxLimit: cc.MaxLimit, CAFile: uc.TLS.CAFile, ServerName: uc.TLS.ServerName, Insecure: uc.TLS.InsecureSkipVerify}
		tr, _ := b.take("transport:"+uc.Name, ts).(*http.Transport)
		if tr == nil {
			if tr, err = buildTransport(uc, cc.MaxLimit, g.dialGuard()); err != nil {
				return nil, err
			}
			b.put("transport:"+uc.Name, ts, tr)
		}
		u := &Upstream{Name: uc.Name, Target: target, RequestTimeout: uc.RequestTimeout, PreserveHost: uc.PreserveHost,
			transport: tr}
		u.Limiter = b.limiter("upstream:"+uc.Name, 0)
		u.Controller = b.controller(u.Limiter, cc)
		u.Bucket = b.bucket("upstream:"+uc.Name, uc.RateLimit)
		if cb := cfg.EffectiveCircuitBreaker(i); cb.On() {
			u.failStatus = map[int]bool{}
			for _, code := range cb.FailureStatuses {
				u.failStatus[code] = true
			}
			bc := circuit.Config{Window: cb.Window, MinRequests: cb.MinRequests, FailureRatio: cb.FailureRatio,
				OpenDuration: cb.OpenDuration, HalfOpenRequests: cb.HalfOpenRequests}
			if br, ok := b.take("breaker:"+uc.Name, bc).(*circuit.Breaker); ok {
				u.Breaker = br
			} else {
				u.Breaker = circuit.New(uc.Name, bc, nil, g.circuitChanged(uc.Name))
				b.put("breaker:"+uc.Name, bc, u.Breaker)
			}
		}
		u.proxy = g.newReverseProxy(u)
		sn.upstreams = append(sn.upstreams, u)
		byName[uc.Name] = u
	}

	budgetByName := map[string]*Budget{}
	for i, bc := range cfg.Budgets {
		cc := cfg.BudgetConcurrency(i)
		bd := &Budget{Name: bc.Name, Limiter: b.limiter("budget:"+bc.Name, 0)}
		bd.Controller = b.controller(bd.Limiter, cc)
		sn.budgets = append(sn.budgets, bd)
		budgetByName[bc.Name] = bd
	}

	wlByName := map[string]*Workload{}
	keepQueues := map[string]bool{}
	for _, wc := range cfg.ResolvedWorkloads() {
		wl := &Workload{Name: wc.Name, cfg: wc, Deadline: wc.Deadline, MaxStream: g.cfg.Limits.LongLived.MaxDuration}
		qc := queueConfig(wc)
		wl.Queue = g.sched.NewQueue(qc) // reused by name: waiters survive the reload
		keepQueues[wc.Name] = true
		if wc.Concurrency != nil {
			wl.Limiter = b.limiter("workload:"+wc.Name, 0)
			wl.Controller = b.controller(wl.Limiter, *wc.Concurrency)
		}
		for _, br := range wc.Budgets {
			wl.Budgets = append(wl.Budgets, budgetClaim{B: budgetByName[br.Name], Cost: int64(br.Cost)})
		}
		wl.Bucket = b.bucket("workload:"+wc.Name, wc.RateLimit)
		if crl := wc.ClientRateLimit; crl != nil && crl.RPS > 0 {
			spec := []any{crl.RPS, crl.Burst, g.cfg.Limits.MaxClients, g.cfg.Limits.ClientIdleTTL}
			if cl, ok := b.take("clients:"+wc.Name, spec).(*admission.ClientLimiter); ok {
				wl.Clients = cl
			} else {
				wl.Clients = admission.NewClientLimiter("workload:"+wc.Name, crl.RPS, crl.Burst,
					g.cfg.Limits.MaxClients, g.cfg.Limits.ClientIdleTTL, nil)
				b.put("clients:"+wc.Name, spec, wl.Clients)
			}
			sn.clientTables = append(sn.clientTables, wl)
		}
		if wc.LongLived != nil {
			wl.LongLived, wl.MaxStream = true, wc.LongLived.MaxDuration
			wl.Streams = b.limiter("streams:"+wc.Name, wc.LongLived.MaxStreams)
		}
		sn.workloads = append(sn.workloads, wl)
		wlByName[wc.Name] = wl
	}

	defWL := wlByName[cfg.DefaultWorkloadName()]
	maxBody := int64(cfg.Limits.MaxRequestBodyBytes)
	for i, rc := range cfg.Routes {
		up := sn.upstreams[0]
		if rc.Upstream != "" {
			up = byName[rc.Upstream]
		}
		rt := &Route{Name: rc.Name, Prefix: rc.PathPrefix, Methods: rc.Methods, Upstream: up, MaxBody: maxBody,
			Workload: defWL, order: i, headerAny: rc.HeaderSource == config.HeaderSourceAny}
		if rc.Path != "" {
			rt.Template = rc.Path
			rt.segs, _ = config.ParseRouteTemplate(rc.Path) // validated
		}
		for _, h := range rc.Hosts {
			rt.Hosts = append(rt.Hosts, strings.ToLower(h))
		}
		for k, v := range rc.Headers {
			rt.Headers = append(rt.Headers, [2]string{http.CanonicalHeaderKey(k), v})
		}
		if rc.Workload != "" {
			rt.Workload = wlByName[rc.Workload]
		}
		if cc := cfg.RouteConcurrency(i); cc != nil {
			rt.Limiter = b.limiter("route:"+rc.Name, 0)
			rt.Controller = b.controller(rt.Limiter, *cc)
		}
		rt.Bucket = b.bucket("route:"+rc.Name, rc.RateLimit)
		if rc.MaxRequestBodyBytes > 0 {
			rt.MaxBody = int64(rc.MaxRequestBodyBytes)
		}
		sn.routes = append(sn.routes, rt)
	}
	def := &Route{Name: "default", Prefix: "/", Upstream: sn.upstreams[0], MaxBody: maxBody, Workload: defWL,
		noRoute: cfg.UnmatchedRoute == config.UnmatchedReject}
	sn.classifier = newClassifier(sn.routes, def, g.trust)
	sn.limiters = append(sn.limiters, g.streams)
	g.sched.RetainOnly(keepQueues)
	return sn, nil
}

func queueConfig(wc config.Workload) queue.Config {
	qc := queue.Config{Name: wc.Name, Level: wc.Level, Weight: wc.Weight, LIFO: wc.Queue.Strategy == config.QueueLIFO}
	if wc.Admission == config.AdmissionQueue {
		qc.MaxLength, qc.MaxWait = wc.Queue.MaxLength, wc.Queue.MaxWait
	}
	return qc
}

// ConfigState describes the active configuration (admin /config, heartbeats).
type ConfigState struct {
	Configured   bool                         `json:"configured"`
	Source       string                       `json:"source"` // local | cache | control_plane | none
	Revision     string                       `json:"revision"`
	Hash         string                       `json:"hash,omitempty"`
	AppliedAt    time.Time                    `json:"applied_at"`
	Applications []config.SnapshotApplication `json:"applications,omitempty"`
}

// Configuration sources.
const (
	SourceNone         = "none"
	SourceLocal        = "local"
	SourceCache        = "cache"
	SourceControlPlane = "control_plane"
)

// Apply validates nothing (cfg must be valid), builds a snapshot reusing the
// current one's state, and installs it atomically. It is serialised and runs
// off the request path. On error the active configuration is unchanged.
func (g *Gateway) Apply(cfg *config.Config, st ConfigState) error {
	g.reloadMu.Lock()
	defer g.reloadMu.Unlock()
	prev := g.active.Load()
	sn, err := g.build(cfg, prev)
	if err != nil {
		g.metrics.ConfigReloads.WithLabelValues(st.Source, "rejected").Inc()
		return fmt.Errorf("building configuration: %w", err)
	}
	g.active.Store(sn)
	st.Configured, st.Hash, st.AppliedAt = true, cfg.Hash(), time.Now()
	g.state.Store(&st)
	if prev != nil {
		// Idle connections of pools that were not carried over; in-flight
		// requests keep their connections until they finish.
		for key, r := range prev.reuse {
			if _, kept := sn.reuse[key]; !kept {
				if tr, ok := r.obj.(*http.Transport); ok {
					tr.CloseIdleConnections()
				}
			}
		}
	}
	g.metrics.ConfigReloads.WithLabelValues(st.Source, "applied").Inc()
	g.metrics.ConfigInfo.Reset()
	g.metrics.ConfigInfo.WithLabelValues(st.Hash, string(g.cfg.Mode)).Set(1)
	g.metrics.ConfigActive.Reset()
	g.metrics.ConfigActive.WithLabelValues(st.Source, st.Revision).Set(1)
	g.metrics.ConfigLastApplied.Set(float64(st.AppliedAt.Unix()))
	g.metrics.Configured.Set(1)
	if prev != nil {
		g.log.Info("configuration applied", "source", st.Source, "revision", st.Revision, "config_hash", st.Hash,
			"upstreams", upstreamSummary(sn), "routes", len(sn.routes), "workloads", len(sn.workloads))
	}
	return nil
}

// ConfirmSource records that the control plane currently publishes the
// active revision (for example, after a restart from the last-known-good
// cache): the source becomes control_plane without rebuilding anything.
func (g *Gateway) ConfirmSource(revision, source string) {
	g.reloadMu.Lock()
	defer g.reloadMu.Unlock()
	st := g.state.Load()
	if st == nil || st.Revision != revision || st.Source == source {
		return
	}
	next := *st
	next.Source = source
	g.state.Store(&next)
	g.metrics.ConfigActive.Reset()
	g.metrics.ConfigActive.WithLabelValues(source, revision).Set(1)
	g.log.Info("active configuration confirmed by the control plane", "revision", revision, "previous_source", st.Source)
}

// ConfigState returns the active configuration's description.
func (g *Gateway) ConfigState() ConfigState {
	if s := g.state.Load(); s != nil {
		return *s
	}
	return ConfigState{Source: SourceNone}
}

// LocalConfig returns the gateway-local configuration (remote snapshots are merged into it).
func (g *Gateway) LocalConfig() *config.Config { return g.cfg }

// RecordReloadRejected counts a configuration that failed validation.
func (g *Gateway) RecordReloadRejected(source string) {
	g.metrics.ConfigReloads.WithLabelValues(source, "rejected").Inc()
}

func upstreamSummary(sn *snapshot) []string {
	out := make([]string, 0, len(sn.upstreams))
	for _, u := range sn.upstreams {
		out = append(out, u.Name+"="+u.Target.Redacted())
	}
	return out
}
