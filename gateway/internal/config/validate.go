package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

// Hard ceilings that no configuration source may exceed.
const (
	MaxConcurrencyCeiling = 100_000
	MaxConnectionsCeiling = 1_000_000
	MaxBodyCeiling        = 1 << 30
	MaxTimeoutCeiling     = 24 * time.Hour
	MaxRoutes             = 1_000
	MaxUpstreams          = 100
)

var knownMethods = []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}

// Validate checks the whole configuration and reports every problem found.
func (c *Config) Validate() error {
	var errs []error
	add := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }

	if c.Mode != ModeProduction && c.Mode != ModeDevelopment {
		add("mode must be %q or %q", ModeProduction, ModeDevelopment)
	}
	s := c.Server
	if _, _, err := net.SplitHostPort(s.Listen); err != nil {
		add("server.listen %q: %v", s.Listen, err)
	}
	if _, _, err := net.SplitHostPort(c.Admin.Listen); err != nil {
		add("admin.listen %q: %v", c.Admin.Listen, err)
	}
	// Port 0 (OS-assigned, used in tests) always yields distinct listeners.
	if _, port, _ := net.SplitHostPort(s.Listen); s.Listen == c.Admin.Listen && port != "0" {
		add("admin.listen must differ from server.listen (management endpoints are never served on the proxy port)")
	}
	positive := map[string]time.Duration{"server.read_header_timeout": s.ReadHeaderTimeout,
		"server.idle_timeout": s.IdleTimeout, "server.shutdown_timeout": s.ShutdownTimeout}
	for name, d := range positive {
		if d <= 0 || d > MaxTimeoutCeiling {
			add("%s must be in (0, %s]", name, MaxTimeoutCeiling)
		}
	}
	for name, d := range map[string]time.Duration{"server.read_timeout": s.ReadTimeout,
		"server.write_timeout": s.WriteTimeout, "server.shutdown_delay": s.ShutdownDelay} {
		if d < 0 || d > MaxTimeoutCeiling {
			add("%s must be in [0, %s]", name, MaxTimeoutCeiling)
		}
	}
	if s.MaxHeaderBytes < 1024 || s.MaxHeaderBytes > 1<<20 {
		add("server.max_header_bytes must be in [1024, 1048576]")
	}
	if s.MaxConnections < 1 || s.MaxConnections > MaxConnectionsCeiling {
		add("server.max_connections must be in [1, %d]", MaxConnectionsCeiling)
	}
	if (s.TLSCertFile == "") != (s.TLSKeyFile == "") {
		add("server.tls_cert_file and server.tls_key_file must be set together")
	}
	if len(s.AllowedMethods) == 0 {
		add("server.allowed_methods must not be empty")
	}
	for _, m := range s.AllowedMethods {
		if !slices.Contains(knownMethods, m) {
			add("server.allowed_methods: unsupported method %q (supported: %s)", m, strings.Join(knownMethods, ", "))
		}
	}
	if c.Admin.Token != "" && len(c.Admin.Token) < 16 {
		add("admin token must be at least 16 characters")
	}

	l := c.Limits
	if l.MaxConcurrency < 1 || l.MaxConcurrency > MaxConcurrencyCeiling {
		add("limits.max_concurrency must be in [1, %d] (unbounded concurrency is not supported)", MaxConcurrencyCeiling)
	}
	if l.MaxRequestBodyBytes < 0 || l.MaxRequestBodyBytes > MaxBodyCeiling {
		add("limits.max_request_body_bytes must be in [0, %d]", MaxBodyCeiling)
	}
	validateRate("limits.rate_limit", l.RateLimit, add)

	if len(c.Upstreams) == 0 && !c.ControlPlane.Enabled() {
		add("no upstream configured: set FLOWSHIELD_UPSTREAM_URL or upstreams[] in the config file (or FLOWSHIELD_CONTROL_PLANE_URL)")
	}
	if len(c.Upstreams) == 0 && len(c.Routes) > 0 {
		add("routes are configured but no upstream is")
	}
	switch c.UnmatchedRoute {
	case "", UnmatchedDefault, UnmatchedReject:
	default:
		add("unmatched_route must be %q or %q", UnmatchedDefault, UnmatchedReject)
	}
	c.validateControlPlane(add)
	if len(c.Upstreams) > MaxUpstreams {
		add("at most %d upstreams are supported", MaxUpstreams)
	}
	names := map[string]bool{}
	for i, u := range c.Upstreams {
		p := fmt.Sprintf("upstreams[%d] (%s)", i, u.Name)
		if !validName(u.Name) {
			add("%s: name is required and must match [A-Za-z0-9._-]{1,64} (it is a metric label)", p)
		}
		if names[u.Name] {
			add("%s: duplicate upstream name", p)
		}
		names[u.Name] = true
		c.validateUpstreamURL(p, u, add)
		if u.MaxConcurrency < 0 || u.MaxConcurrency > MaxConcurrencyCeiling {
			add("%s: max_concurrency must be in [1, %d]", p, MaxConcurrencyCeiling)
		}
		c.UpstreamConcurrency(i).validate(p+".concurrency", add)
		for name, d := range map[string]time.Duration{"dial_timeout": u.DialTimeout,
			"tls_handshake_timeout": u.TLSHandshakeTimeout, "response_header_timeout": u.ResponseHeaderTimeout,
			"request_timeout": u.RequestTimeout, "idle_conn_timeout": u.IdleConnTimeout} {
			if d <= 0 || d > MaxTimeoutCeiling {
				add("%s: %s must be in (0, %s]", p, name, MaxTimeoutCeiling)
			}
		}
		if u.MaxIdleConnsPerHost < 1 || u.MaxIdleConnsPerHost > 10_000 {
			add("%s: max_idle_conns_per_host must be in [1, 10000]", p)
		}
		if u.TLS.InsecureSkipVerify && c.Mode != ModeDevelopment {
			add("%s: tls.insecure_skip_verify is only permitted in development mode", p)
		}
		if u.RateLimit != nil {
			validateRate(p+".rate_limit", *u.RateLimit, add)
		}
		if u.CircuitBreaker != nil {
			validateCB(p+".circuit_breaker", *u.CircuitBreaker, add)
		}
		if u.TLS.CAFile != "" {
			if _, err := os.Stat(u.TLS.CAFile); err != nil {
				add("%s: tls.ca_file: %v", p, err)
			}
		}
	}

	if len(c.Routes) > MaxRoutes {
		add("at most %d routes are supported", MaxRoutes)
	}
	routeNames := map[string]bool{"default": true}
	for i, r := range c.Routes {
		p := fmt.Sprintf("routes[%d] (%s)", i, r.Name)
		if !validName(r.Name) || routeNames[r.Name] {
			add("%s: name is required, unique, not \"default\", and [A-Za-z0-9._-]{1,64}", p)
		}
		routeNames[r.Name] = true
		switch {
		case r.Path != "" && r.PathPrefix != "":
			add("%s: set either path or path_prefix, not both", p)
		case r.Path != "":
			if _, err := ParseRouteTemplate(r.Path); err != nil {
				add("%s: path: %v", p, err)
			}
		case !strings.HasPrefix(r.PathPrefix, "/"):
			add("%s: path_prefix must start with /", p)
		}
		if len(r.Hosts) > MaxRouteHosts {
			add("%s: at most %d hosts", p, MaxRouteHosts)
		}
		for _, h := range r.Hosts {
			if h == "" || strings.ContainsAny(h, " /:@") {
				add("%s: invalid host %q (hostname only, no port)", p, h)
			}
		}
		if len(r.Headers) > MaxRouteHeaders {
			add("%s: at most %d header conditions", p, MaxRouteHeaders)
		}
		switch r.HeaderSource {
		case "", HeaderSourceTrustedProxy, HeaderSourceAny:
		default:
			add("%s: header_source must be %q or %q", p, HeaderSourceTrustedProxy, HeaderSourceAny)
		}
		for k := range r.Headers {
			if !validHeaderName(k) {
				add("%s: invalid header name %q", p, k)
			}
		}
		if r.Workload != "" && !slices.ContainsFunc(c.workloadConfigs(), func(w WorkloadConfig) bool { return w.Name == r.Workload }) {
			add("%s: unknown workload %q", p, r.Workload)
		}
		if r.Upstream != "" && !names[r.Upstream] {
			add("%s: unknown upstream %q", p, r.Upstream)
		}
		for _, m := range r.Methods {
			if !slices.Contains(s.AllowedMethods, m) {
				add("%s: method %q is not in server.allowed_methods", p, m)
			}
		}
		if r.MaxConcurrency < 0 || r.MaxConcurrency > MaxConcurrencyCeiling {
			add("%s: max_concurrency must be in [0, %d] (0 = only the upstream limit applies)", p, MaxConcurrencyCeiling)
		}
		if rc := c.RouteConcurrency(i); rc != nil {
			rc.validate(p+".concurrency", add)
		}
		if r.RateLimit != nil {
			validateRate(p+".rate_limit", *r.RateLimit, add)
		}
		if r.MaxRequestBodyBytes < 0 || r.MaxRequestBodyBytes > MaxBodyCeiling {
			add("%s: max_request_body_bytes must be in [0, %d]", p, MaxBodyCeiling)
		}
	}

	c.validateTraffic(add)

	if _, err := ParseTrustedProxies(c.Security.TrustedProxies); err != nil {
		add("security.trusted_proxies: %v", err)
	}

	switch c.Logging.Level {
	case "debug", "info", "warn", "error":
	default:
		add("logging.level must be debug, info, warn or error")
	}
	if c.Logging.AccessLogSampleRate < 0 || c.Logging.AccessLogSampleRate > 1 {
		add("logging.access_log_sample_rate must be in [0, 1]")
	}
	if c.Logging.RejectionLogsPerSec < 0 {
		add("logging.rejection_logs_per_sec must be >= 0")
	}
	if c.RequestID.Header == "" {
		add("request_id.header must not be empty")
	}
	return errors.Join(errs...)
}

func validateRate(p string, r RateLimitConfig, add func(string, ...any)) {
	if r.RPS < 0 || r.RPS > 10_000_000 {
		add("%s.rps must be in [0, 10000000] (0 disables)", p)
	}
	if r.RPS > 0 && (r.Burst < 1 || r.Burst > 10_000_000) {
		add("%s.burst must be in [1, 10000000] when rps > 0", p)
	}
}

var linkLocal4 = netip.MustParsePrefix("169.254.0.0/16")
var linkLocal6 = netip.MustParsePrefix("fe80::/10")

func (c *Config) validateUpstreamURL(p string, u UpstreamConfig, add func(string, ...any)) {
	parsed, err := url.Parse(u.URL)
	if err != nil || u.URL == "" {
		add("%s: url %q is not a valid URL", p, u.URL)
		return
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		add("%s: url scheme must be http or https", p)
	}
	if parsed.User != nil {
		add("%s: url must not contain credentials", p)
	}
	if parsed.Hostname() == "" {
		add("%s: url must include a host", p)
	}
	if parsed.RawQuery != "" || parsed.Fragment != "" {
		add("%s: url must not contain a query or fragment", p)
	}
	host := strings.ToLower(parsed.Hostname())
	if ip, err := netip.ParseAddr(host); err == nil && !c.Security.AllowLinkLocalUpstreams {
		if linkLocal4.Contains(ip.Unmap()) || linkLocal6.Contains(ip) {
			add("%s: link-local upstream %s is blocked (cloud metadata protection); set security.allow_link_local_upstreams to override", p, host)
		}
	}
	if allowed := c.Security.AllowedUpstreamHosts; len(allowed) > 0 {
		ok := false
		for _, a := range allowed {
			if strings.EqualFold(a, host) || strings.EqualFold(a, parsed.Host) {
				ok = true
			}
		}
		if !ok {
			add("%s: upstream host %q is not in security.allowed_upstream_hosts", p, host)
		}
	}
}

// ParseTrustedProxies parses IPs and CIDRs.
func ParseTrustedProxies(entries []string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, e := range entries {
		if strings.Contains(e, "/") {
			p, err := netip.ParsePrefix(e)
			if err != nil {
				return nil, err
			}
			out = append(out, p.Masked())
			continue
		}
		ip, err := netip.ParseAddr(e)
		if err != nil {
			return nil, fmt.Errorf("invalid IP or CIDR %q", e)
		}
		out = append(out, netip.PrefixFrom(ip.Unmap(), ip.Unmap().BitLen()))
	}
	return out, nil
}

func validHeaderName(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}
