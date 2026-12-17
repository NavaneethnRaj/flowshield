// Package gateway implements the FlowShield data plane: a reverse proxy with
// foundational admission control (fixed concurrency limits, token-bucket rate
// limits, size and connection limits) and secure forwarding.
package gateway

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"flowshield/gateway/internal/admission"
	"flowshield/gateway/internal/circuit"
	"flowshield/gateway/internal/config"
	"flowshield/gateway/internal/control"
	"flowshield/gateway/internal/logging"
	"flowshield/gateway/internal/queue"
	"flowshield/gateway/internal/telemetry"
)

type Gateway struct {
	cfg          *config.Config
	log          *slog.Logger
	metrics      *telemetry.Metrics
	version      string
	upstreams    []*Upstream
	routes       []*Route
	classifier   *classifier
	globalBucket *admission.TokenBucket
	trust        trust
	methods      map[string]bool
	allowHeader  string
	allowedHosts map[string]bool
	redactor     *logging.Redactor
	rejectLog    logLimiter
	draining     atomic.Bool
	buffers      *bufferPool
	controllers  []*control.Controller
	byLimiter    map[*admission.Limiter]*control.Controller
	// Phase 4
	workloads    []*Workload
	budgets      []*Budget
	sched        *queue.Scheduler
	streams      *admission.Limiter // gateway-wide long-lived slots
	clientHeader string
	clientTables []*Workload // workloads with a per-client rate limit
	stopTicker   chan struct{}
	tickerDone   chan struct{}

	proxyServer *http.Server
	adminServer *http.Server
	proxyLn     net.Listener
	adminLn     net.Listener
}

// New builds a gateway from a validated configuration.
func New(cfg *config.Config, log *slog.Logger, version string) (*Gateway, error) {
	g := &Gateway{
		cfg: cfg, log: log, version: version,
		metrics:      telemetry.New(version),
		methods:      map[string]bool{},
		allowedHosts: map[string]bool{},
		redactor:     logging.NewRedactor(cfg.Logging.RedactHeaders, cfg.Logging.RedactQueryParams),
		globalBucket: admission.NewTokenBucket("global", cfg.Limits.RateLimit.RPS, cfg.Limits.RateLimit.Burst, nil),
		buffers:      newBufferPool(),
		byLimiter:    map[*admission.Limiter]*control.Controller{},
		stopTicker:   make(chan struct{}),
		tickerDone:   make(chan struct{}),
	}
	if cfg.Logging.RejectionLogsPerSec > 0 {
		g.rejectLog = logLimiter{b: admission.NewTokenBucket("reject-log", cfg.Logging.RejectionLogsPerSec,
			int(cfg.Logging.RejectionLogsPerSec)+1, nil)}
	}
	for _, m := range cfg.Server.AllowedMethods {
		g.methods[m] = true
	}
	g.allowHeader = strings.Join(cfg.Server.AllowedMethods, ", ")
	for _, h := range cfg.Security.AllowedHosts {
		g.allowedHosts[strings.ToLower(h)] = true
	}
	prefixes, err := config.ParseTrustedProxies(cfg.Security.TrustedProxies)
	if err != nil {
		return nil, err
	}
	g.trust = trust{prefixes: prefixes}
	g.clientHeader = cfg.Limits.ClientIdentityHeader()
	g.sched = queue.New(cfg.Limits.Queue.MaxTotal, cfg.Limits.Queue.AgingInterval, nil, (*queueObserver)(g))
	g.sched.SetStarvationGuard(cfg.Limits.Queue.StarvationGuard)
	g.streams = admission.NewLimiter("streams:gateway", cfg.Limits.LongLived.MaxStreams)

	byName := map[string]*Upstream{}
	var limiters []*admission.Limiter
	for i, uc := range cfg.Upstreams {
		target, err := url.Parse(uc.URL)
		if err != nil {
			return nil, err
		}
		cc := cfg.UpstreamConcurrency(i)
		tr, err := buildTransport(uc, cc.MaxLimit)
		if err != nil {
			return nil, err
		}
		u := &Upstream{Name: uc.Name, Target: target, RequestTimeout: uc.RequestTimeout, PreserveHost: uc.PreserveHost,
			Limiter: admission.NewLimiter("upstream:"+uc.Name, cc.InitialLimit), transport: tr}
		if uc.RateLimit != nil {
			u.Bucket = admission.NewTokenBucket("upstream:"+uc.Name, uc.RateLimit.RPS, uc.RateLimit.Burst, nil)
		}
		if cb := cfg.EffectiveCircuitBreaker(i); cb.On() {
			u.failStatus = map[int]bool{}
			for _, code := range cb.FailureStatuses {
				u.failStatus[code] = true
			}
			u.Breaker = circuit.New(uc.Name, circuit.Config{Window: cb.Window, MinRequests: cb.MinRequests,
				FailureRatio: cb.FailureRatio, OpenDuration: cb.OpenDuration, HalfOpenRequests: cb.HalfOpenRequests},
				nil, g.circuitChanged(u))
		}
		u.Controller = g.newController(u.Limiter, cc)
		u.proxy = g.newReverseProxy(u)
		g.upstreams = append(g.upstreams, u)
		byName[uc.Name] = u
		limiters = append(limiters, u.Limiter)
	}
	budgetByName := map[string]*Budget{}
	for i, bc := range cfg.Budgets {
		cc := cfg.BudgetConcurrency(i)
		b := &Budget{Name: bc.Name, Limiter: admission.NewLimiter("budget:"+bc.Name, cc.InitialLimit)}
		b.Controller = g.newController(b.Limiter, cc)
		g.budgets = append(g.budgets, b)
		budgetByName[bc.Name] = b
		limiters = append(limiters, b.Limiter)
	}
	wlByName := map[string]*Workload{}
	for _, wc := range cfg.ResolvedWorkloads() {
		wl := &Workload{Name: wc.Name, cfg: wc, Deadline: wc.Deadline, MaxStream: cfg.Limits.LongLived.MaxDuration}
		qc := queue.Config{Name: wc.Name, Level: wc.Level, Weight: wc.Weight, LIFO: wc.Queue.Strategy == config.QueueLIFO}
		if wc.Admission == config.AdmissionQueue {
			qc.MaxLength, qc.MaxWait = wc.Queue.MaxLength, wc.Queue.MaxWait
		}
		wl.Queue = g.sched.NewQueue(qc)
		if wc.Concurrency != nil {
			wl.Limiter = admission.NewLimiter("workload:"+wc.Name, wc.Concurrency.InitialLimit)
			wl.Controller = g.newController(wl.Limiter, *wc.Concurrency)
			limiters = append(limiters, wl.Limiter)
		}
		for _, br := range wc.Budgets {
			wl.Budgets = append(wl.Budgets, budgetClaim{B: budgetByName[br.Name], Cost: int64(br.Cost)})
		}
		if wc.RateLimit != nil {
			wl.Bucket = admission.NewTokenBucket("workload:"+wc.Name, wc.RateLimit.RPS, wc.RateLimit.Burst, nil)
		}
		if crl := wc.ClientRateLimit; crl != nil && crl.RPS > 0 {
			wl.Clients = admission.NewClientLimiter("workload:"+wc.Name, crl.RPS, crl.Burst,
				cfg.Limits.MaxClients, cfg.Limits.ClientIdleTTL, nil)
			g.clientTables = append(g.clientTables, wl)
		}
		if wc.LongLived != nil {
			wl.LongLived, wl.MaxStream = true, wc.LongLived.MaxDuration
			wl.Streams = admission.NewLimiter("streams:"+wc.Name, wc.LongLived.MaxStreams)
			limiters = append(limiters, wl.Streams)
		}
		g.workloads = append(g.workloads, wl)
		wlByName[wc.Name] = wl
	}
	defWL := wlByName[cfg.DefaultWorkloadName()]
	maxBody := int64(cfg.Limits.MaxRequestBodyBytes)
	for i, rc := range cfg.Routes {
		up := g.upstreams[0]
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
			rt.Limiter = admission.NewLimiter("route:"+rc.Name, cc.InitialLimit)
			rt.Controller = g.newController(rt.Limiter, *cc)
			limiters = append(limiters, rt.Limiter)
		}
		if rc.RateLimit != nil {
			rt.Bucket = admission.NewTokenBucket("route:"+rc.Name, rc.RateLimit.RPS, rc.RateLimit.Burst, nil)
		}
		if rc.MaxRequestBodyBytes > 0 {
			rt.MaxBody = int64(rc.MaxRequestBodyBytes)
		}
		g.routes = append(g.routes, rt)
	}
	def := &Route{Name: "default", Prefix: "/", Upstream: g.upstreams[0], MaxBody: maxBody, Workload: defWL}
	g.classifier = newClassifier(g.routes, def, g.trust)
	limiters = append(limiters, g.streams)
	g.metrics.RegisterLimiters(limiters)
	g.metrics.RegisterTraffic(g.queueStats, g.circuitStats, g.clientStats)
	g.metrics.RegisterControllers(g.controllers)
	g.metrics.ConfigInfo.WithLabelValues(cfg.Hash(), string(cfg.Mode)).Set(1)
	return g, nil
}

func (g *Gateway) Metrics() *telemetry.Metrics { return g.metrics }

// Start opens both listeners and begins serving. Use Shutdown to stop.
func (g *Gateway) Start() error {
	s := g.cfg.Server
	ln, err := net.Listen("tcp", s.Listen)
	if err != nil {
		return fmt.Errorf("proxy listener: %w", err)
	}
	adminLn, err := net.Listen("tcp", g.cfg.Admin.Listen)
	if err != nil {
		_ = ln.Close()
		return fmt.Errorf("admin listener: %w", err)
	}
	g.proxyLn = newLimitListener(ln, s.MaxConnections, g.metrics)
	g.adminLn = adminLn
	g.proxyServer = &http.Server{
		Handler:           g,
		ReadHeaderTimeout: s.ReadHeaderTimeout,
		ReadTimeout:       s.ReadTimeout,
		WriteTimeout:      s.WriteTimeout,
		IdleTimeout:       s.IdleTimeout,
		MaxHeaderBytes:    s.MaxHeaderBytes,
		ErrorLog:          slog.NewLogLogger(g.log.Handler(), slog.LevelDebug),
		// "OPTIONS *" must reach our validation (and be refused), not Go's built-in handler.
		DisableGeneralOptionsHandler: true,
	}
	g.adminServer = &http.Server{
		Handler:           g.adminHandler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	go g.tick()
	go g.serve(g.proxyServer, g.proxyLn, s.TLSCertFile, s.TLSKeyFile)
	go g.serve(g.adminServer, g.adminLn, "", "")
	g.log.Info("gateway started", "version", g.version, "mode", g.cfg.Mode, "listen", g.proxyLn.Addr().String(),
		"admin_listen", g.adminLn.Addr().String(), "config_hash", g.cfg.Hash(), "tls", s.TLSCertFile != "",
		"upstreams", g.upstreamSummary(), "controllers", g.controllerSummary())
	for _, u := range g.cfg.Upstreams {
		if u.TLS.InsecureSkipVerify {
			g.log.Warn("upstream TLS verification DISABLED (development mode only)", "upstream", u.Name)
		}
	}
	return nil
}

func (g *Gateway) serve(srv *http.Server, ln net.Listener, cert, key string) {
	var err error
	if cert != "" {
		err = srv.ServeTLS(ln, cert, key)
	} else {
		err = srv.Serve(ln)
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		g.log.Error("server stopped", "error", err)
	}
}

func (g *Gateway) ProxyAddr() string { return g.proxyLn.Addr().String() }
func (g *Gateway) AdminAddr() string { return g.adminLn.Addr().String() }

// Shutdown: readiness fails, optional delay (load-balancer deregistration),
// stop accepting, drain in-flight requests until the context ends, then
// force-close what remains.
func (g *Gateway) Shutdown(ctx context.Context) error {
	g.draining.Store(true)
	g.metrics.Draining.Set(1)
	g.log.Info("shutdown started", "delay", g.cfg.Server.ShutdownDelay.String())
	if d := g.cfg.Server.ShutdownDelay; d > 0 {
		select {
		case <-time.After(d):
		case <-ctx.Done():
		}
	}
	// Queued requests are rejected (503 shutting_down) rather than drained.
	g.sched.Close(errShuttingDown)
	err := g.proxyServer.Shutdown(ctx)
	if err != nil {
		g.log.Warn("drain deadline reached; closing remaining connections", "error", err)
		_ = g.proxyServer.Close()
	}
	for _, u := range g.upstreams {
		u.transport.CloseIdleConnections()
	}
	select {
	case <-g.stopTicker:
	default:
		close(g.stopTicker)
	}
	<-g.tickerDone
	actx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = g.adminServer.Shutdown(actx)
	g.log.Info("shutdown complete")
	return err
}

// newController creates the controller of one admission scope.
func (g *Gateway) newController(l *admission.Limiter, cc config.ConcurrencyConfig) *control.Controller {
	c := control.New(l.Name(), cc, l, nil, (*observer)(g))
	g.controllers = append(g.controllers, c)
	g.byLimiter[l] = c
	return c
}

// tick drives window expiry and staleness for all controllers.
func (g *Gateway) tick() {
	defer close(g.tickerDone)
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	n := 0
	for {
		select {
		case <-g.stopTicker:
			return
		case <-t.C:
			for _, c := range g.controllers {
				c.Tick()
			}
			g.sched.Kick()      // safety net against a missed wake-up
			if n++; n%20 == 0 { // every 5 s
				for _, wl := range g.clientTables {
					wl.Clients.Sweep()
				}
			}
		}
	}
}

func (g *Gateway) controllerSummary() []string {
	out := make([]string, 0, len(g.controllers))
	for _, c := range g.controllers {
		s := c.Snapshot()
		out = append(out, fmt.Sprintf("%s=%s/%s[%d..%d]@%d", s.Scope, s.Algorithm, s.Mode, s.Config.MinLimit, s.Config.MaxLimit, s.Limit))
	}
	return out
}

// Controllers exposes the controllers (tests, status).
func (g *Gateway) Controllers() []*control.Controller { return g.controllers }

// observer adapts controller decisions to metrics and logs.
type observer Gateway

func (o *observer) LimitChanged(e control.Event) {
	g := (*Gateway)(o)
	dir := "set"
	switch {
	case e.Reason == control.ReasonInitial:
	case e.New > e.Old:
		dir = "increase"
	case e.New < e.Old:
		dir = "decrease"
	}
	g.metrics.LimitChanges.WithLabelValues(e.Scope, dir, string(e.Reason)).Inc()
	if e.New > e.Old && g.sched != nil {
		g.sched.Kick() // more capacity: hand it to waiters now
	}
	attrs := []any{"scope", e.Scope, "algorithm", e.Algorithm, "mode", e.Mode, "old", e.Old, "new", e.New, "reason", string(e.Reason)}
	for k, v := range e.Signal {
		attrs = append(attrs, k, v)
	}
	g.log.Info("concurrency limit changed", attrs...)
}

func (o *observer) Decided(scope string, r control.Reason) {
	(*Gateway)(o).metrics.Decisions.WithLabelValues(scope, string(r)).Inc()
}

func (g *Gateway) upstreamSummary() []string {
	out := make([]string, 0, len(g.upstreams))
	for _, u := range g.upstreams {
		out = append(out, u.Name+"="+u.Target.Redacted())
	}
	return out
}

// ---- admin listener ----------------------------------------------------------

func (g *Gateway) adminHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		if g.draining.Load() {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "draining"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	metrics := promhttp.HandlerFor(g.metrics.Registry, promhttp.HandlerOpts{})
	mux.Handle("GET /metrics", g.requireToken(metrics))
	mux.Handle("GET /status", g.requireToken(http.HandlerFunc(g.status)))
	mux.Handle("GET /controllers", g.requireToken(http.HandlerFunc(g.controllersStatus)))
	mux.Handle("GET /queues", g.requireToken(http.HandlerFunc(g.queuesStatus)))
	mux.Handle("GET /circuits", g.requireToken(http.HandlerFunc(g.circuitsStatus)))
	mux.Handle("POST /circuits/{upstream}/reset", g.requireToken(g.circuitControl("reset")))
	mux.Handle("POST /circuits/{upstream}/open", g.requireToken(g.circuitControl("open")))
	return mux
}

func (g *Gateway) requireToken(next http.Handler) http.Handler {
	want := g.cfg.Admin.Token
	if want == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="flowshield-admin"`)
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// controllersStatus returns every controller's snapshot plus its recent limit changes.
func (g *Gateway) controllersStatus(w http.ResponseWriter, _ *http.Request) {
	type entry struct {
		control.Snapshot
		RecentChanges []control.Event `json:"recent_changes"`
	}
	out := make([]entry, 0, len(g.controllers))
	for _, c := range g.controllers {
		out = append(out, entry{Snapshot: c.Snapshot(), RecentChanges: c.Events()})
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(out)
}

func (g *Gateway) status(w http.ResponseWriter, _ *http.Request) {
	type scope struct {
		Name     string `json:"name"`
		Limit    int64  `json:"limit"`
		InFlight int64  `json:"inflight"`
	}
	type route struct {
		Name     string   `json:"name"`
		Match    string   `json:"path"`
		Template bool     `json:"template,omitempty"`
		Hosts    []string `json:"hosts,omitempty"`
		Headers  []string `json:"header_conditions,omitempty"`
		Workload string   `json:"workload"`
		Methods  []string `json:"methods,omitempty"`
		Upstream string   `json:"upstream"`
		MaxBody  int64    `json:"max_request_body_bytes"`
		Scope    *scope   `json:"concurrency,omitempty"`
		RateRPS  float64  `json:"rate_limit_tokens,omitempty"`
	}
	out := map[string]any{
		"version": g.version, "mode": g.cfg.Mode, "config_hash": g.cfg.Hash(), "draining": g.draining.Load(),
	}
	var ups []map[string]any
	for _, u := range g.upstreams {
		ups = append(ups, map[string]any{"name": u.Name, "url": u.Target.Redacted(),
			"concurrency":     scope{u.Limiter.Name(), u.Limiter.Limit(), u.Limiter.InFlight()},
			"request_timeout": u.RequestTimeout.String()})
	}
	out["upstreams"] = ups
	var rts []route
	for _, r := range append(append([]*Route{}, g.routes...), g.classifier.def) {
		rt := route{Name: r.Name, Match: r.Label(), Template: r.Template != "", Hosts: r.Hosts, Workload: r.Workload.Name,
			Methods: r.Methods, Upstream: r.Upstream.Name, MaxBody: r.MaxBody}
		for _, h := range r.Headers {
			rt.Headers = append(rt.Headers, h[0]) // names only: values may be sensitive
		}
		if r.Limiter != nil {
			rt.Scope = &scope{r.Limiter.Name(), r.Limiter.Limit(), r.Limiter.InFlight()}
		}
		if r.Bucket != nil {
			rt.RateRPS = r.Bucket.Tokens()
		}
		rts = append(rts, rt)
	}
	out["routes"] = rts
	var wls []map[string]any
	for _, wl := range g.workloads {
		m := map[string]any{"name": wl.Name, "admission": wl.cfg.Admission, "priority": wl.cfg.Priority,
			"weight": wl.cfg.Weight, "long_lived": wl.LongLived}
		if wl.Queue.Waits() {
			m["queue"] = wl.cfg.Queue
		}
		if wl.Deadline > 0 {
			m["deadline"] = wl.Deadline.String()
		}
		if wl.Limiter != nil {
			m["concurrency"] = scope{wl.Limiter.Name(), wl.Limiter.Limit(), wl.Limiter.InFlight()}
		}
		var bs []string
		for _, b := range wl.Budgets {
			bs = append(bs, fmt.Sprintf("%s×%d", b.B.Name, b.Cost))
		}
		m["budgets"] = bs
		m["client_rate_limited"] = wl.Clients != nil
		wls = append(wls, m)
	}
	out["workloads"] = wls
	var bds []scope
	for _, b := range g.budgets {
		bds = append(bds, scope{b.Limiter.Name(), b.Limiter.Limit(), b.Limiter.InFlight()})
	}
	out["budgets"] = bds
	out["streams"] = scope{g.streams.Name(), g.streams.Limit(), g.streams.InFlight()}
	var ctls []control.Snapshot
	for _, c := range g.controllers {
		ctls = append(ctls, c.Snapshot())
	}
	out["controllers"] = ctls
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(out)
}
