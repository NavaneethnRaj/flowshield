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
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"flowshield/gateway/internal/admission"
	"flowshield/gateway/internal/config"
	"flowshield/gateway/internal/control"
	"flowshield/gateway/internal/logging"
	"flowshield/gateway/internal/queue"
	"flowshield/gateway/internal/telemetry"
)

type Gateway struct {
	cfg          *config.Config // gateway-local configuration (listeners, security, logging, global limits)
	log          *slog.Logger
	metrics      *telemetry.Metrics
	version      string
	globalBucket *admission.TokenBucket
	trust        trust
	methods      map[string]bool
	allowHeader  string
	allowedHosts map[string]bool
	redactor     *logging.Redactor
	rejectLog    logLimiter
	draining     atomic.Bool
	buffers      *bufferPool
	sched        *queue.Scheduler
	streams      *admission.Limiter // gateway-wide long-lived slots
	clientHeader string
	stopTicker   chan struct{}
	tickerDone   chan struct{}

	// Routing configuration (reloadable, Phase 5). nil: not configured yet
	// (cold start without configuration) — every request is refused with
	// 503 not_configured and readiness fails (fail closed, ADR-0010).
	active     atomic.Pointer[snapshot]
	state      atomic.Pointer[ConfigState]
	reloadMu   sync.Mutex
	syncStatus atomic.Pointer[func() any]

	proxyServer *http.Server
	adminServer *http.Server
	proxyLn     net.Listener
	adminLn     net.Listener
}

// New builds a gateway from a validated configuration. When cfg has
// upstreams they become the initial routing configuration (source "local");
// a gateway configured only with a control plane starts unconfigured and
// receives its routing configuration through Apply.
func New(cfg *config.Config, log *slog.Logger, version string) (*Gateway, error) {
	g := &Gateway{
		cfg: cfg, log: log, version: version,
		metrics:      telemetry.New(version),
		methods:      map[string]bool{},
		allowedHosts: map[string]bool{},
		redactor:     logging.NewRedactor(cfg.Logging.RedactHeaders, cfg.Logging.RedactQueryParams),
		globalBucket: admission.NewTokenBucket("global", cfg.Limits.RateLimit.RPS, cfg.Limits.RateLimit.Burst, nil),
		buffers:      newBufferPool(),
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

	g.metrics.RegisterLimiters(func() []*admission.Limiter {
		if sn := g.active.Load(); sn != nil {
			return sn.limiters
		}
		return []*admission.Limiter{g.streams}
	})
	g.metrics.RegisterTraffic(g.queueStats, g.circuitStats, g.clientStats)
	g.metrics.RegisterControllers(func() []*control.Controller {
		if sn := g.active.Load(); sn != nil {
			return sn.controllers
		}
		return nil
	})
	if len(cfg.Upstreams) > 0 {
		if err := g.Apply(cfg, ConfigState{Source: SourceLocal, Revision: "local-" + cfg.Hash()}); err != nil {
			return nil, err
		}
	}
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
	cs := g.ConfigState()
	g.log.Info("gateway started", "version", g.version, "mode", g.cfg.Mode, "listen", g.proxyLn.Addr().String(),
		"admin_listen", g.adminLn.Addr().String(), "config_source", cs.Source, "config_revision", cs.Revision,
		"config_hash", cs.Hash, "tls", s.TLSCertFile != "", "control_plane", g.cfg.ControlPlane.Enabled(),
		"upstreams", g.upstreamSummary(), "controllers", g.controllerSummary())
	if sn := g.active.Load(); sn != nil {
		for _, u := range sn.cfg.Upstreams {
			if u.TLS.InsecureSkipVerify {
				g.log.Warn("upstream TLS verification DISABLED (development mode only)", "upstream", u.Name)
			}
		}
	} else {
		g.log.Warn("no routing configuration yet: refusing traffic (503 not_configured) until one is received from the control plane")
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
	if sn := g.active.Load(); sn != nil {
		for _, u := range sn.upstreams {
			u.transport.CloseIdleConnections()
		}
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
			sn := g.active.Load()
			if sn != nil {
				for _, c := range sn.controllers {
					c.Tick()
				}
			}
			g.sched.Kick()                   // safety net against a missed wake-up
			if n++; n%20 == 0 && sn != nil { // every 5 s
				for _, wl := range sn.clientTables {
					wl.Clients.Sweep()
				}
			}
		}
	}
}

func (g *Gateway) controllerSummary() []string {
	cs := g.Controllers()
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		s := c.Snapshot()
		out = append(out, fmt.Sprintf("%s=%s/%s[%d..%d]@%d", s.Scope, s.Algorithm, s.Mode, s.Config.MinLimit, s.Config.MaxLimit, s.Limit))
	}
	return out
}

// Controllers exposes the active controllers (tests, status).
func (g *Gateway) Controllers() []*control.Controller {
	if sn := g.active.Load(); sn != nil {
		return sn.controllers
	}
	return nil
}

// snap returns the active routing snapshot (nil when not configured).
func (g *Gateway) snap() *snapshot { return g.active.Load() }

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
	if sn := g.active.Load(); sn != nil {
		return upstreamSummary(sn)
	}
	return nil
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
		if g.active.Load() == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "not_configured"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})
	metrics := promhttp.HandlerFor(g.metrics.Registry, promhttp.HandlerOpts{})
	mux.Handle("GET /metrics", g.requireToken(metrics))
	mux.Handle("GET /status", g.requireToken(http.HandlerFunc(g.status)))
	mux.Handle("GET /controllers", g.requireToken(http.HandlerFunc(g.controllersStatus)))
	mux.Handle("GET /config", g.requireToken(http.HandlerFunc(g.configStatus)))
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
	cs := g.Controllers()
	out := make([]entry, 0, len(cs))
	for _, c := range cs {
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
	cst := g.ConfigState()
	out := map[string]any{
		"version": g.version, "mode": g.cfg.Mode, "config_hash": cst.Hash, "config_source": cst.Source,
		"config_revision": cst.Revision, "configured": cst.Configured, "draining": g.draining.Load(),
	}
	out["streams"] = scope{g.streams.Name(), g.streams.Limit(), g.streams.InFlight()}
	sn := g.active.Load()
	if sn == nil {
		writeAdminJSON(w, http.StatusOK, out)
		return
	}
	var ups []map[string]any
	for _, u := range sn.upstreams {
		ups = append(ups, map[string]any{"name": u.Name, "url": u.Target.Redacted(),
			"concurrency":     scope{u.Limiter.Name(), u.Limiter.Limit(), u.Limiter.InFlight()},
			"request_timeout": u.RequestTimeout.String()})
	}
	out["upstreams"] = ups
	var rts []route
	for _, r := range append(append([]*Route{}, sn.routes...), sn.classifier.def) {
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
	for _, wl := range sn.workloads {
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
	for _, b := range sn.budgets {
		bds = append(bds, scope{b.Limiter.Name(), b.Limiter.Limit(), b.Limiter.InFlight()})
	}
	out["budgets"] = bds
	var ctls []control.Snapshot
	for _, c := range sn.controllers {
		ctls = append(ctls, c.Snapshot())
	}
	out["controllers"] = ctls
	writeAdminJSON(w, http.StatusOK, out)
}

// configStatus: GET /config — the active configuration's source and
// revision, plus the control-plane synchronisation status when enabled.
func (g *Gateway) configStatus(w http.ResponseWriter, _ *http.Request) {
	out := map[string]any{"active": g.ConfigState(), "control_plane_enabled": g.cfg.ControlPlane.Enabled()}
	if f := g.syncStatus.Load(); f != nil {
		out["sync"] = (*f)()
	}
	writeAdminJSON(w, http.StatusOK, out)
}

// SetSyncStatus registers the control-plane client's status function (admin /config).
func (g *Gateway) SetSyncStatus(f func() any) { g.syncStatus.Store(&f) }
