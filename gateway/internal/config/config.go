// Package config loads, merges and validates the gateway configuration.
//
// Precedence (lowest → highest): built-in defaults → YAML file
// (FLOWSHIELD_CONFIG_FILE) → FLOWSHIELD_* environment variables. The merged
// result is validated as a whole; an invalid configuration prevents startup.
package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Mode selects security posture. Development relaxes nothing by default; it
// only *permits* a few development conveniences (e.g. insecure upstream TLS).
type Mode string

const (
	ModeProduction  Mode = "production"
	ModeDevelopment Mode = "development"
)

type Config struct {
	Mode      Mode             `yaml:"mode" json:"mode"`
	Server    ServerConfig     `yaml:"server" json:"server"`
	Admin     AdminConfig      `yaml:"admin" json:"admin"`
	Limits    LimitsConfig     `yaml:"limits" json:"limits"`
	Upstreams []UpstreamConfig `yaml:"upstreams" json:"upstreams"`
	Routes    []RouteConfig    `yaml:"routes" json:"routes"`
	Workloads []WorkloadConfig `yaml:"workloads" json:"workloads,omitempty"`
	Budgets   []BudgetConfig   `yaml:"budgets" json:"budgets,omitempty"`
	Policies  []PolicyConfig   `yaml:"policies" json:"policies,omitempty"`
	Security  SecurityConfig   `yaml:"security" json:"security"`
	Logging   LoggingConfig    `yaml:"logging" json:"logging"`
	RequestID RequestIDConfig  `yaml:"request_id" json:"request_id"`
	// UnmatchedRoute: what happens to a request no route matches. "default"
	// (or empty) forwards it to the first upstream with the default workload;
	// "reject" answers 404 no_route (multi-application gateways, Phase 5).
	UnmatchedRoute string `yaml:"unmatched_route" json:"unmatched_route,omitempty"`
	// ControlPlane enables configuration pull from the control plane (Phase 5).
	ControlPlane ControlPlaneConfig `yaml:"control_plane" json:"control_plane"`
}

// Values of Config.UnmatchedRoute.
const (
	UnmatchedDefault = "default"
	UnmatchedReject  = "reject"
)

// ControlPlaneConfig: where and how the gateway pulls its routing
// configuration. Empty URL: standalone (local configuration only).
type ControlPlaneConfig struct {
	URL string `yaml:"url" json:"url,omitempty"`
	// Token authenticates this gateway (per-gateway credential). Only from
	// the environment or a file, never inline YAML.
	TokenFile    string        `yaml:"token_file" json:"token_file,omitempty"`
	Token        string        `yaml:"-" json:"-"`
	CAFile       string        `yaml:"ca_file" json:"ca_file,omitempty"`
	InstanceID   string        `yaml:"instance_id" json:"instance_id,omitempty"` // default: hostname
	PollInterval time.Duration `yaml:"poll_interval" json:"poll_interval,omitempty"`
	Timeout      time.Duration `yaml:"timeout" json:"timeout,omitempty"`
	// CacheFile persists the last applied (last-known-good) snapshot so the
	// gateway can restart without the control plane. Empty: no persistence.
	CacheFile string `yaml:"cache_file" json:"cache_file,omitempty"`
}

// Enabled reports whether control-plane synchronisation is configured.
func (c ControlPlaneConfig) Enabled() bool { return c.URL != "" }

type ServerConfig struct {
	Listen            string        `yaml:"listen" json:"listen"`
	ReadHeaderTimeout time.Duration `yaml:"read_header_timeout" json:"read_header_timeout"`
	ReadTimeout       time.Duration `yaml:"read_timeout" json:"read_timeout"`
	WriteTimeout      time.Duration `yaml:"write_timeout" json:"write_timeout"`
	IdleTimeout       time.Duration `yaml:"idle_timeout" json:"idle_timeout"`
	ShutdownTimeout   time.Duration `yaml:"shutdown_timeout" json:"shutdown_timeout"`
	ShutdownDelay     time.Duration `yaml:"shutdown_delay" json:"shutdown_delay"`
	MaxHeaderBytes    int           `yaml:"max_header_bytes" json:"max_header_bytes"`
	MaxConnections    int           `yaml:"max_connections" json:"max_connections"`
	TLSCertFile       string        `yaml:"tls_cert_file" json:"tls_cert_file"`
	TLSKeyFile        string        `yaml:"tls_key_file" json:"tls_key_file"`
	AllowWebSocket    bool          `yaml:"allow_websocket" json:"allow_websocket"`
	AllowedMethods    []string      `yaml:"allowed_methods" json:"allowed_methods"`
}

type AdminConfig struct {
	Listen string `yaml:"listen" json:"listen"`
	// Token protects /metrics and /status when set. Only from the environment
	// (FLOWSHIELD_ADMIN_TOKEN) or a file, never inline YAML.
	TokenFile string `yaml:"token_file" json:"token_file"`
	Token     string `yaml:"-" json:"-"`
}

type LimitsConfig struct {
	// MaxConcurrency is the default per-upstream concurrency safety bound
	// (the fixed limit for algorithm "fixed", max_limit for adaptive algorithms).
	MaxConcurrency int `yaml:"max_concurrency" json:"max_concurrency"`
	// Concurrency is the default controller configuration for upstreams that
	// do not define their own. Unset fields take built-in defaults.
	Concurrency         *ConcurrencyConfig `yaml:"concurrency" json:"concurrency,omitempty"`
	MaxRequestBodyBytes ByteSize           `yaml:"max_request_body_bytes" json:"max_request_body_bytes"`
	RateLimit           RateLimitConfig    `yaml:"rate_limit" json:"rate_limit"`
	// Phase 4.
	DefaultWorkload string                `yaml:"default_workload" json:"default_workload,omitempty"`
	Queue           QueueLimits           `yaml:"queue" json:"queue"`
	ClientIdentity  string                `yaml:"client_identity" json:"client_identity"` // "ip" or "header:<Name>"
	MaxClients      int                   `yaml:"max_clients" json:"max_clients"`
	ClientIdleTTL   time.Duration         `yaml:"client_idle_ttl" json:"client_idle_ttl"`
	LongLived       LongLivedConfig       `yaml:"long_lived" json:"long_lived"`
	CircuitBreaker  *CircuitBreakerConfig `yaml:"circuit_breaker" json:"circuit_breaker,omitempty"` // default for every upstream
}

// RateLimitConfig: token bucket. RPS 0 disables it.
type RateLimitConfig struct {
	RPS   float64 `yaml:"rps" json:"rps"`
	Burst int     `yaml:"burst" json:"burst"`
}

type UpstreamConfig struct {
	Name                  string             `yaml:"name" json:"name"`
	URL                   string             `yaml:"url" json:"url"`
	MaxConcurrency        int                `yaml:"max_concurrency" json:"max_concurrency"`
	Concurrency           *ConcurrencyConfig `yaml:"concurrency" json:"concurrency,omitempty"`
	PreserveHost          bool               `yaml:"preserve_host" json:"preserve_host"`
	DialTimeout           time.Duration      `yaml:"dial_timeout" json:"dial_timeout"`
	TLSHandshakeTimeout   time.Duration      `yaml:"tls_handshake_timeout" json:"tls_handshake_timeout"`
	ResponseHeaderTimeout time.Duration      `yaml:"response_header_timeout" json:"response_header_timeout"`
	RequestTimeout        time.Duration      `yaml:"request_timeout" json:"request_timeout"`
	IdleConnTimeout       time.Duration      `yaml:"idle_conn_timeout" json:"idle_conn_timeout"`
	MaxIdleConnsPerHost   int                `yaml:"max_idle_conns_per_host" json:"max_idle_conns_per_host"`
	TLS                   UpstreamTLS        `yaml:"tls" json:"tls"`
	// Phase 4: application-level rate limit and circuit breaker.
	RateLimit      *RateLimitConfig      `yaml:"rate_limit" json:"rate_limit,omitempty"`
	CircuitBreaker *CircuitBreakerConfig `yaml:"circuit_breaker" json:"circuit_breaker,omitempty"`
}

type UpstreamTLS struct {
	CAFile             string `yaml:"ca_file" json:"ca_file"`
	ServerName         string `yaml:"server_name" json:"server_name"`
	InsecureSkipVerify bool   `yaml:"insecure_skip_verify" json:"insecure_skip_verify"`
}

type RouteConfig struct {
	Name       string `yaml:"name" json:"name"`
	PathPrefix string `yaml:"path_prefix" json:"path_prefix,omitempty"`
	// Path is a route template ("/api/events/{id}", "/files/{*}"); exclusive with PathPrefix.
	Path string `yaml:"path" json:"path,omitempty"`
	// Hosts restricts the route to these Host values (case-insensitive, port ignored).
	Hosts []string `yaml:"hosts" json:"hosts,omitempty"`
	// Headers: every listed header must equal the value (explicit configuration only).
	Headers map[string]string `yaml:"headers" json:"headers,omitempty"`
	// HeaderSource: "trusted_proxy" (default) matches header conditions only on
	// requests whose immediate peer is a trusted proxy, so clients cannot pick
	// their own workload by sending a header; "any" matches every request.
	HeaderSource string `yaml:"header_source" json:"header_source,omitempty"`
	// Workload group of the route (default: limits.default_workload).
	Workload            string             `yaml:"workload" json:"workload,omitempty"`
	Methods             []string           `yaml:"methods" json:"methods"`
	Upstream            string             `yaml:"upstream" json:"upstream"`
	MaxConcurrency      int                `yaml:"max_concurrency" json:"max_concurrency"`
	Concurrency         *ConcurrencyConfig `yaml:"concurrency" json:"concurrency,omitempty"` // optional per-route controller
	RateLimit           *RateLimitConfig   `yaml:"rate_limit" json:"rate_limit"`
	MaxRequestBodyBytes ByteSize           `yaml:"max_request_body_bytes" json:"max_request_body_bytes"`
}

type SecurityConfig struct {
	// AllowedUpstreamHosts: when non-empty, every upstream host must be listed.
	AllowedUpstreamHosts []string `yaml:"allowed_upstream_hosts" json:"allowed_upstream_hosts"`
	// TrustedProxies: CIDRs/IPs whose X-Forwarded-* headers are believed. Empty by default.
	TrustedProxies []string `yaml:"trusted_proxies" json:"trusted_proxies"`
	// AllowedHosts: when non-empty, inbound Host must be one of these.
	AllowedHosts []string `yaml:"allowed_hosts" json:"allowed_hosts"`
	// AllowLinkLocalUpstreams permits 169.254.0.0/16, fe80::/10 (cloud metadata) upstreams.
	AllowLinkLocalUpstreams bool `yaml:"allow_link_local_upstreams" json:"allow_link_local_upstreams"`
}

type LoggingConfig struct {
	Level               string   `yaml:"level" json:"level"`
	AccessLog           bool     `yaml:"access_log" json:"access_log"`
	AccessLogSampleRate float64  `yaml:"access_log_sample_rate" json:"access_log_sample_rate"`
	RejectionLogsPerSec float64  `yaml:"rejection_logs_per_sec" json:"rejection_logs_per_sec"`
	LogHeaders          bool     `yaml:"log_headers" json:"log_headers"`
	RedactHeaders       []string `yaml:"redact_headers" json:"redact_headers"`
	RedactQueryParams   []string `yaml:"redact_query_params" json:"redact_query_params"`
}

type RequestIDConfig struct {
	Header        string `yaml:"header" json:"header"`
	TrustIncoming bool   `yaml:"trust_incoming" json:"trust_incoming"`
}

// ByteSize accepts integers or strings such as "64KiB", "10MiB", "1GiB", "1MB".
type ByteSize int64

func (b *ByteSize) UnmarshalYAML(unmarshal func(any) error) error {
	var s string
	if err := unmarshal(&s); err != nil {
		return err
	}
	v, err := ParseByteSize(s)
	if err != nil {
		return err
	}
	*b = v
	return nil
}

func ParseByteSize(s string) (ByteSize, error) {
	s = strings.TrimSpace(s)
	units := []struct {
		suffix string
		mult   int64
	}{{"GiB", 1 << 30}, {"MiB", 1 << 20}, {"KiB", 1 << 10}, {"GB", 1e9}, {"MB", 1e6}, {"KB", 1e3}, {"B", 1}}
	mult := int64(1)
	for _, u := range units {
		if strings.HasSuffix(s, u.suffix) {
			mult = u.mult
			s = strings.TrimSpace(strings.TrimSuffix(s, u.suffix))
			break
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalid byte size %q", s)
	}
	return ByteSize(n * mult), nil
}

// Default returns the built-in secure defaults. There is no default upstream:
// one must be configured.
func Default() Config {
	return Config{
		Mode: ModeProduction,
		Server: ServerConfig{
			Listen:            ":8080",
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       60 * time.Second,
			WriteTimeout:      0, // per-request deadline is upstream.request_timeout; 0 allows streaming
			IdleTimeout:       120 * time.Second,
			ShutdownTimeout:   30 * time.Second,
			MaxHeaderBytes:    64 << 10,
			MaxConnections:    10_000,
			AllowedMethods:    []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		},
		Admin: AdminConfig{Listen: ":8081"},
		Limits: LimitsConfig{
			MaxConcurrency:      256,
			MaxRequestBodyBytes: 10 << 20,
			Queue:               QueueLimits{MaxTotal: 10_000, AgingInterval: 100 * time.Millisecond, StarvationGuard: 10},
			ClientIdentity:      ClientIdentityIP,
			MaxClients:          100_000,
			ClientIdleTTL:       5 * time.Minute,
			LongLived:           LongLivedConfig{MaxStreams: 1_000, MaxDuration: time.Hour},
		},
		Security: SecurityConfig{},
		Logging: LoggingConfig{
			Level:               "info",
			AccessLog:           true,
			AccessLogSampleRate: 1.0,
			RejectionLogsPerSec: 10,
			RedactHeaders: []string{"Authorization", "Proxy-Authorization", "Cookie", "Set-Cookie",
				"X-Api-Key", "X-Auth-Token", "X-Csrf-Token"},
			RedactQueryParams: []string{"token", "access_token", "id_token", "refresh_token", "password",
				"passwd", "secret", "api_key", "apikey", "key", "signature", "sig", "code", "auth"},
		},
		RequestID: RequestIDConfig{Header: "X-Request-Id", TrustIncoming: true},
	}
}

// upstreamDefaults fills unset per-upstream values. max_concurrency is left
// as configured; 0 means "inherit limits.max_concurrency" (see UpstreamConcurrency).
func upstreamDefaults(u *UpstreamConfig) {
	if u.DialTimeout == 0 {
		u.DialTimeout = 5 * time.Second
	}
	if u.TLSHandshakeTimeout == 0 {
		u.TLSHandshakeTimeout = 10 * time.Second
	}
	if u.ResponseHeaderTimeout == 0 {
		u.ResponseHeaderTimeout = 30 * time.Second
	}
	if u.RequestTimeout == 0 {
		u.RequestTimeout = 60 * time.Second
	}
	if u.IdleConnTimeout == 0 {
		u.IdleConnTimeout = 90 * time.Second
	}
	if u.MaxIdleConnsPerHost == 0 {
		u.MaxIdleConnsPerHost = 256
	}
}

// Hash is a stable fingerprint of the effective configuration (secrets excluded).
func (c *Config) Hash() string {
	b, _ := json.Marshal(c)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}
