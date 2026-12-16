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
	if u.MaxConcurrency != 256 || u.RequestTimeout != 60*time.Second || u.DialTimeout != 5*time.Second {
		t.Fatalf("defaults not applied: %+v", u)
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
	if c.Limits.MaxConcurrency != 99 || c.Upstreams[0].MaxConcurrency != 99 || c.Upstreams[1].MaxConcurrency != 7 {
		t.Fatalf("max concurrency precedence wrong: %d %d %d", c.Limits.MaxConcurrency,
			c.Upstreams[0].MaxConcurrency, c.Upstreams[1].MaxConcurrency)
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
