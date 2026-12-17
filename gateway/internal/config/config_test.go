package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func env(kv ...string) []string { return kv }

func TestStandaloneEnvOnly(t *testing.T) {
	c, err := Load(env("FLOWSHIELD_UPSTREAM_URL=http://backend:8000"))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Upstreams) != 1 || c.Upstreams[0].Name != "default" || c.Upstreams[0].URL != "http://backend:8000" {
		t.Fatalf("unexpected upstreams: %+v", c.Upstreams)
	}
	u := c.Upstreams[0]
	if u.RequestTimeout != 60*time.Second || u.DialTimeout != 5*time.Second {
		t.Fatalf("defaults not applied: %+v", u)
	}
	cc := c.UpstreamConcurrency(0)
	if cc.Algorithm != DefaultAlgorithm || cc.Mode != ModeProtect || cc.MaxLimit != 256 || cc.InitialLimit != 8 || cc.MinLimit != 2 {
		t.Fatalf("adaptive defaults not applied: %+v", cc)
	}
	if c.Mode != ModeProduction || c.Server.Listen != ":8080" || c.Admin.Listen != ":8081" {
		t.Fatal("unexpected server defaults")
	}
}

func TestNoUpstreamRefusesToStart(t *testing.T) {
	_, err := Load(nil)
	if err == nil || !strings.Contains(err.Error(), "no upstream configured") {
		t.Fatalf("expected missing upstream error, got %v", err)
	}
}

func TestUnknownEnvVariableRejected(t *testing.T) {
	_, err := Load(env("FLOWSHIELD_UPSTREAM_URL=http://b", "FLOWSHIELD_MAX_CONCURENCY=5"))
	if err == nil || !strings.Contains(err.Error(), "FLOWSHIELD_MAX_CONCURENCY") {
		t.Fatalf("expected unknown variable error, got %v", err)
	}
}

func writeFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "gw.yaml")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestYAMLFileAndEnvPrecedence(t *testing.T) {
	p := writeFile(t, `
mode: development
limits:
  max_concurrency: 50
  max_request_body_bytes: 2MiB
  rate_limit: {rps: 100, burst: 20}
upstreams:
  - name: default
    url: http://from-file:8000
    request_timeout: 5s
  - name: other
    url: https://other.internal
    max_concurrency: 7
routes:
  - name: writes
    path_prefix: /api/bookings
    methods: [POST]
    max_concurrency: 4
    rate_limit: {rps: 10, burst: 5}
`)
	c, err := Load(env("FLOWSHIELD_CONFIG_FILE="+p, "FLOWSHIELD_UPSTREAM_URL=http://from-env:9000",
		"FLOWSHIELD_MAX_CONCURRENCY=99"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Upstreams[0].URL != "http://from-env:9000" {
		t.Fatal("env must override file")
	}
	if c.Upstreams[0].RequestTimeout != 5*time.Second {
		t.Fatal("file value must survive when env does not set it")
	}
	if c.Limits.MaxConcurrency != 99 || c.UpstreamConcurrency(0).MaxLimit != 99 || c.UpstreamConcurrency(1).MaxLimit != 7 {
		t.Fatalf("max concurrency precedence wrong: %d %d %d", c.Limits.MaxConcurrency,
			c.UpstreamConcurrency(0).MaxLimit, c.UpstreamConcurrency(1).MaxLimit)
	}
	if c.Limits.MaxRequestBodyBytes != 2<<20 || c.Routes[0].RateLimit.Burst != 5 {
		t.Fatal("file values not loaded")
	}
}

func TestYAMLUnknownFieldRejected(t *testing.T) {
	p := writeFile(t, "upstreams:\n  - name: a\n    url: http://a\n    max_concurency: 3\n")
	if _, err := Load(env("FLOWSHIELD_CONFIG_FILE=" + p)); err == nil || !strings.Contains(err.Error(), "max_concurency") {
		t.Fatalf("expected unknown field error, got %v", err)
	}
}

func TestEmptyYAMLUsesDefaults(t *testing.T) {
	p := writeFile(t, "")
	if _, err := Load(env("FLOWSHIELD_CONFIG_FILE="+p, "FLOWSHIELD_UPSTREAM_URL=http://b")); err != nil {
		t.Fatal(err)
	}
}

func TestValidationErrors(t *testing.T) {
	cases := map[string][]string{
		"scheme":         {"FLOWSHIELD_UPSTREAM_URL=ftp://b"},
		"credentials":    {"FLOWSHIELD_UPSTREAM_URL=http://user:pw@b"},
		"query":          {"FLOWSHIELD_UPSTREAM_URL=http://b/?x=1"},
		"no host":        {"FLOWSHIELD_UPSTREAM_URL=http://"},
		"metadata ip":    {"FLOWSHIELD_UPSTREAM_URL=http://169.254.169.254"},
		"allowlist":      {"FLOWSHIELD_UPSTREAM_URL=http://evil:80", "FLOWSHIELD_ALLOWED_UPSTREAM_HOSTS=backend"},
		"insecure prod":  {"FLOWSHIELD_UPSTREAM_URL=https://b", "FLOWSHIELD_UPSTREAM_INSECURE_SKIP_VERIFY=true"},
		"zero conc":      {"FLOWSHIELD_UPSTREAM_URL=http://b", "FLOWSHIELD_MAX_CONCURRENCY=0"},
		"huge conc":      {"FLOWSHIELD_UPSTREAM_URL=http://b", "FLOWSHIELD_MAX_CONCURRENCY=1000001"},
		"rate no burst":  {"FLOWSHIELD_UPSTREAM_URL=http://b", "FLOWSHIELD_RATE_LIMIT_RPS=10"},
		"bad duration":   {"FLOWSHIELD_UPSTREAM_URL=http://b", "FLOWSHIELD_UPSTREAM_REQUEST_TIMEOUT=soon"},
		"same listeners": {"FLOWSHIELD_UPSTREAM_URL=http://b", "FLOWSHIELD_ADMIN_LISTEN=:8080"},
		"bad proxy cidr": {"FLOWSHIELD_UPSTREAM_URL=http://b", "FLOWSHIELD_TRUSTED_PROXIES=10.0.0.0/99"},
		"short token":    {"FLOWSHIELD_UPSTREAM_URL=http://b", "FLOWSHIELD_ADMIN_TOKEN=short"},
		"bad mode":       {"FLOWSHIELD_UPSTREAM_URL=http://b", "FLOWSHIELD_MODE=staging"},
		"bad body size":  {"FLOWSHIELD_UPSTREAM_URL=http://b", "FLOWSHIELD_MAX_REQUEST_BODY_BYTES=lots"},
	}
	for name, e := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(e); err == nil {
				t.Fatalf("expected validation error for %v", e)
			}
		})
	}
}

func TestInsecureAllowedInDevelopment(t *testing.T) {
	if _, err := Load(env("FLOWSHIELD_MODE=development", "FLOWSHIELD_UPSTREAM_URL=https://b",
		"FLOWSHIELD_UPSTREAM_INSECURE_SKIP_VERIFY=true")); err != nil {
		t.Fatal(err)
	}
}

func TestRouteValidation(t *testing.T) {
	p := writeFile(t, `
upstreams: [{name: a, url: "http://a"}]
routes:
  - {name: x, path_prefix: "nope", upstream: missing, methods: [TRACE]}
  - {name: default, path_prefix: /d}
`)
	_, err := Load(env("FLOWSHIELD_CONFIG_FILE=" + p))
	if err == nil {
		t.Fatal("expected errors")
	}
	for _, want := range []string{"path_prefix must start with /", "unknown upstream", "TRACE", "not \"default\""} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing error %q in %v", want, err)
		}
	}
}

func TestByteSize(t *testing.T) {
	for in, want := range map[string]ByteSize{"1024": 1024, "64KiB": 64 << 10, "10MiB": 10 << 20, "1GB": 1e9, "5 MiB": 5 << 20} {
		got, err := ParseByteSize(in)
		if err != nil || got != want {
			t.Errorf("%s: got %d %v", in, got, err)
		}
	}
	if _, err := ParseByteSize("-1"); err == nil {
		t.Error("negative must fail")
	}
}

func TestAdminTokenFromFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "tok")
	_ = os.WriteFile(p, []byte("0123456789abcdef0123\n"), 0o600)
	c, err := Load(env("FLOWSHIELD_UPSTREAM_URL=http://b", "FLOWSHIELD_ADMIN_TOKEN_FILE="+p))
	if err != nil || c.Admin.Token != "0123456789abcdef0123" {
		t.Fatalf("token not loaded: %v", err)
	}
	if strings.Contains(c.Hash(), "0123456789") {
		t.Fatal("hash must not embed token")
	}
}

func TestSupportedEnvDocumented(t *testing.T) {
	if len(SupportedEnv()) < 20 {
		t.Fatal("env list unexpectedly short")
	}
}

func TestConcurrencyFromYAMLPartialBlocksAreCompleted(t *testing.T) {
	p := writeFile(t, `
limits:
  max_concurrency: 100
  concurrency: {algorithm: aimd, latency_target: 300ms, aimd: {increase: 2}}
upstreams:
  - name: default
    url: http://a
  - name: slow
    url: http://b
    max_concurrency: 40
    concurrency: {algorithm: gradient, mode: observe, initial_limit: 5, gradient: {tolerance: 2}}
routes:
  - {name: writes, path_prefix: /w, concurrency: {algorithm: aimd, max_limit: 12}}
  - {name: legacy, path_prefix: /l, max_concurrency: 6}
  - {name: plain, path_prefix: /p}
`)
	c, err := Load(env("FLOWSHIELD_CONFIG_FILE=" + p))
	if err != nil {
		t.Fatal(err)
	}
	d := c.UpstreamConcurrency(0)
	if d.Algorithm != AlgorithmAIMD || d.LatencyTarget != 300*time.Millisecond || d.AIMD.Increase != 2 ||
		d.AIMD.DecreaseFactor != 0.9 || d.MaxLimit != 100 || d.MinSamples != 20 {
		t.Fatalf("global block not completed: %+v", d)
	}
	s := c.UpstreamConcurrency(1)
	if s.Algorithm != AlgorithmGradient || s.Mode != ModeObserve || s.MaxLimit != 40 || s.InitialLimit != 5 ||
		s.Gradient.Tolerance != 2 || s.Gradient.Smoothing != 0.2 {
		t.Fatalf("upstream block not completed: %+v", s)
	}
	if w := c.RouteConcurrency(0); w == nil || w.MaxLimit != 12 || w.Algorithm != AlgorithmAIMD {
		t.Fatalf("route block: %+v", w)
	}
	if l := c.RouteConcurrency(1); l == nil || l.Algorithm != AlgorithmFixed || l.MaxLimit != 6 || l.InitialLimit != 6 {
		t.Fatalf("legacy route max_concurrency must map to a fixed scope: %+v", l)
	}
	if c.RouteConcurrency(2) != nil {
		t.Fatal("routes without limits have no own scope")
	}
}

func TestConcurrencyEnv(t *testing.T) {
	c, err := Load(env("FLOWSHIELD_UPSTREAM_URL=http://b", "FLOWSHIELD_CONCURRENCY_ALGORITHM=aimd",
		"FLOWSHIELD_CONCURRENCY_MODE=observe", "FLOWSHIELD_INITIAL_CONCURRENCY=4", "FLOWSHIELD_MIN_CONCURRENCY=1",
		"FLOWSHIELD_LATENCY_TARGET=200ms", "FLOWSHIELD_MAX_CONCURRENCY=50"))
	if err != nil {
		t.Fatal(err)
	}
	cc := c.UpstreamConcurrency(0)
	if cc.Algorithm != AlgorithmAIMD || cc.Mode != ModeObserve || cc.InitialLimit != 4 || cc.MinLimit != 1 ||
		cc.LatencyTarget != 200*time.Millisecond || cc.MaxLimit != 50 {
		t.Fatalf("env not applied: %+v", cc)
	}
}

func TestFixedAlgorithmUsesMaxLimit(t *testing.T) {
	c, err := Load(env("FLOWSHIELD_UPSTREAM_URL=http://b", "FLOWSHIELD_CONCURRENCY_ALGORITHM=fixed", "FLOWSHIELD_MAX_CONCURRENCY=16"))
	if err != nil {
		t.Fatal(err)
	}
	if cc := c.UpstreamConcurrency(0); cc.InitialLimit != 16 || cc.MinLimit != 16 || cc.MaxLimit != 16 {
		t.Fatalf("fixed must enforce max_limit: %+v", cc)
	}
}

func TestConcurrencyValidation(t *testing.T) {
	cases := map[string][]string{
		"bad algorithm":   {"FLOWSHIELD_CONCURRENCY_ALGORITHM=pid"},
		"bad mode":        {"FLOWSHIELD_CONCURRENCY_MODE=enforce"},
		"observe+fixed":   {"FLOWSHIELD_CONCURRENCY_ALGORITHM=fixed", "FLOWSHIELD_CONCURRENCY_MODE=observe"},
		"initial > max":   {"FLOWSHIELD_INITIAL_CONCURRENCY=300"},
		"min > initial":   {"FLOWSHIELD_MIN_CONCURRENCY=9"},
		"negative target": {"FLOWSHIELD_LATENCY_TARGET=-1s"},
	}
	for name, e := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(append([]string{"FLOWSHIELD_UPSTREAM_URL=http://b"}, e...)); err == nil {
				t.Fatalf("expected error for %v", e)
			}
		})
	}
	p := writeFile(t, `
upstreams:
  - name: a
    url: http://a
    concurrency: {aimd: {decrease_factor: 1.5}, gradient: {tolerance: 0.5}, latency_percentile: 1.2, min_duration: 10s, max_duration: 1s}
`)
	_, err := Load(env("FLOWSHIELD_CONFIG_FILE=" + p))
	for _, want := range []string{"aimd", "gradient", "latency_percentile", "min_duration"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %v", want, err)
		}
	}
}
