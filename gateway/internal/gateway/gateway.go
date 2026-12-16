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
	"flowshield/gateway/internal/config"
	"flowshield/gateway/internal/logging"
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

	byName := map[string]*Upstream{}
	var limiters []*admission.Limiter
	for _, uc := range cfg.Upstreams {
		target, err := url.Parse(uc.URL)
		if err != nil {
			return nil, err
		}
		tr, err := buildTransport(uc)
		if err != nil {
			return nil, err
		}
		u := &Upstream{Name: uc.Name, Target: target, RequestTimeout: uc.RequestTimeout, PreserveHost: uc.PreserveHost,
			Limiter: admission.NewLimiter("upstream:"+uc.Name, uc.MaxConcurrency), transport: tr}
		u.proxy = g.newReverseProxy(u)
		g.upstreams = append(g.upstreams, u)
		byName[uc.Name] = u
		limiters = append(limiters, u.Limiter)
	}
	maxBody := int64(cfg.Limits.MaxRequestBodyBytes)
	for _, rc := range cfg.Routes {
		up := g.upstreams[0]
		if rc.Upstream != "" {
			up = byName[rc.Upstream]
		}
		rt := &Route{Name: rc.Name, Prefix: rc.PathPrefix, Methods: rc.Methods, Upstream: up, MaxBody: maxBody}
		if rc.MaxConcurrency > 0 {
			rt.Limiter = admission.NewLimiter("route:"+rc.Name, rc.MaxConcurrency)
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
	def := &Route{Name: "default", Prefix: "/", Upstream: g.upstreams[0], MaxBody: maxBody}
	g.classifier = newClassifier(g.routes, def)
	g.metrics.RegisterLimiters(limiters)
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
	go g.serve(g.proxyServer, g.proxyLn, s.TLSCertFile, s.TLSKeyFile)
	go g.serve(g.adminServer, g.adminLn, "", "")
	g.log.Info("gateway started", "version", g.version, "mode", g.cfg.Mode, "listen", g.proxyLn.Addr().String(),
		"admin_listen", g.adminLn.Addr().String(), "config_hash", g.cfg.Hash(), "tls", s.TLSCertFile != "",
		"upstreams", g.upstreamSummary())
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
	err := g.proxyServer.Shutdown(ctx)
	if err != nil {
		g.log.Warn("drain deadline reached; closing remaining connections", "error", err)
		_ = g.proxyServer.Close()
	}
	for _, u := range g.upstreams {
		u.transport.CloseIdleConnections()
	}
	actx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = g.adminServer.Shutdown(actx)
	g.log.Info("shutdown complete")
	return err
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

func (g *Gateway) status(w http.ResponseWriter, _ *http.Request) {
	type scope struct {
		Name     string `json:"name"`
		Limit    int64  `json:"limit"`
		InFlight int64  `json:"inflight"`
	}
	type route struct {
		Name     string   `json:"name"`
		Prefix   string   `json:"path_prefix"`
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
		rt := route{Name: r.Name, Prefix: r.Prefix, Methods: r.Methods, Upstream: r.Upstream.Name, MaxBody: r.MaxBody}
		if r.Limiter != nil {
			rt.Scope = &scope{r.Limiter.Name(), r.Limiter.Limit(), r.Limiter.InFlight()}
		}
		if r.Bucket != nil {
			rt.RateRPS = r.Bucket.Tokens()
		}
		rts = append(rts, rt)
	}
	out["routes"] = rts
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(out)
}
