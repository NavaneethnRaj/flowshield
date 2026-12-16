package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const envPrefix = "FLOWSHIELD_"

// DefaultUpstreamName is used for the upstream configured by FLOWSHIELD_UPSTREAM_URL.
const DefaultUpstreamName = "default"

// envSetters maps each supported environment variable to how it modifies the
// configuration. Unknown FLOWSHIELD_* variables are rejected (typo safety).
var envSetters = map[string]func(c *Config, v string) error{
	"FLOWSHIELD_CONFIG_FILE": func(*Config, string) error { return nil }, // consumed by Load
	"FLOWSHIELD_MODE":        func(c *Config, v string) error { c.Mode = Mode(v); return nil },
	"FLOWSHIELD_LISTEN":      func(c *Config, v string) error { c.Server.Listen = v; return nil },
	"FLOWSHIELD_ADMIN_LISTEN": func(c *Config, v string) error {
		c.Admin.Listen = v
		return nil
	},
	"FLOWSHIELD_ADMIN_TOKEN":      func(c *Config, v string) error { c.Admin.Token = v; return nil },
	"FLOWSHIELD_ADMIN_TOKEN_FILE": func(c *Config, v string) error { c.Admin.TokenFile = v; return nil },
	"FLOWSHIELD_UPSTREAM_URL": func(c *Config, v string) error {
		defaultUpstream(c).URL = v
		return nil
	},
	"FLOWSHIELD_UPSTREAM_REQUEST_TIMEOUT": durationSetter(func(c *Config) *time.Duration {
		return &defaultUpstream(c).RequestTimeout
	}),
	"FLOWSHIELD_UPSTREAM_RESPONSE_HEADER_TIMEOUT": durationSetter(func(c *Config) *time.Duration {
		return &defaultUpstream(c).ResponseHeaderTimeout
	}),
	"FLOWSHIELD_UPSTREAM_DIAL_TIMEOUT": durationSetter(func(c *Config) *time.Duration {
		return &defaultUpstream(c).DialTimeout
	}),
	"FLOWSHIELD_UPSTREAM_CA_FILE": func(c *Config, v string) error {
		defaultUpstream(c).TLS.CAFile = v
		return nil
	},
	"FLOWSHIELD_UPSTREAM_TLS_SERVER_NAME": func(c *Config, v string) error {
		defaultUpstream(c).TLS.ServerName = v
		return nil
	},
	"FLOWSHIELD_UPSTREAM_INSECURE_SKIP_VERIFY": boolSetter(func(c *Config) *bool {
		return &defaultUpstream(c).TLS.InsecureSkipVerify
	}),
	"FLOWSHIELD_PRESERVE_HOST":   boolSetter(func(c *Config) *bool { return &defaultUpstream(c).PreserveHost }),
	"FLOWSHIELD_MAX_CONCURRENCY": intSetter(func(c *Config) *int { return &c.Limits.MaxConcurrency }),
	"FLOWSHIELD_MAX_CONNECTIONS": intSetter(func(c *Config) *int { return &c.Server.MaxConnections }),
	"FLOWSHIELD_MAX_REQUEST_BODY_BYTES": func(c *Config, v string) error {
		b, err := ParseByteSize(v)
		c.Limits.MaxRequestBodyBytes = b
		return err
	},
	"FLOWSHIELD_RATE_LIMIT_RPS": func(c *Config, v string) error {
		f, err := strconv.ParseFloat(v, 64)
		c.Limits.RateLimit.RPS = f
		return err
	},
	"FLOWSHIELD_RATE_LIMIT_BURST": intSetter(func(c *Config) *int { return &c.Limits.RateLimit.Burst }),
	"FLOWSHIELD_SHUTDOWN_TIMEOUT": durationSetter(func(c *Config) *time.Duration { return &c.Server.ShutdownTimeout }),
	"FLOWSHIELD_SHUTDOWN_DELAY":   durationSetter(func(c *Config) *time.Duration { return &c.Server.ShutdownDelay }),
	"FLOWSHIELD_TRUSTED_PROXIES": func(c *Config, v string) error {
		c.Security.TrustedProxies = splitList(v)
		return nil
	},
	"FLOWSHIELD_ALLOWED_UPSTREAM_HOSTS": func(c *Config, v string) error {
		c.Security.AllowedUpstreamHosts = splitList(v)
		return nil
	},
	"FLOWSHIELD_ALLOWED_HOSTS": func(c *Config, v string) error {
		c.Security.AllowedHosts = splitList(v)
		return nil
	},
	"FLOWSHIELD_ALLOW_WEBSOCKET": boolSetter(func(c *Config) *bool { return &c.Server.AllowWebSocket }),
	"FLOWSHIELD_TLS_CERT_FILE":   func(c *Config, v string) error { c.Server.TLSCertFile = v; return nil },
	"FLOWSHIELD_TLS_KEY_FILE":    func(c *Config, v string) error { c.Server.TLSKeyFile = v; return nil },
	"FLOWSHIELD_LOG_LEVEL":       func(c *Config, v string) error { c.Logging.Level = v; return nil },
	"FLOWSHIELD_ACCESS_LOG":      boolSetter(func(c *Config) *bool { return &c.Logging.AccessLog }),
	"FLOWSHIELD_ACCESS_LOG_SAMPLE_RATE": func(c *Config, v string) error {
		f, err := strconv.ParseFloat(v, 64)
		c.Logging.AccessLogSampleRate = f
		return err
	},
}

// SupportedEnv lists the supported environment variables (documentation, tests).
func SupportedEnv() []string {
	keys := make([]string, 0, len(envSetters))
	for k := range envSetters {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func defaultUpstream(c *Config) *UpstreamConfig {
	for i := range c.Upstreams {
		if c.Upstreams[i].Name == DefaultUpstreamName {
			return &c.Upstreams[i]
		}
	}
	c.Upstreams = append([]UpstreamConfig{{Name: DefaultUpstreamName}}, c.Upstreams...)
	return &c.Upstreams[0]
}

func durationSetter(f func(*Config) *time.Duration) func(*Config, string) error {
	return func(c *Config, v string) error {
		d, err := time.ParseDuration(v)
		*f(c) = d
		return err
	}
}

func intSetter(f func(*Config) *int) func(*Config, string) error {
	return func(c *Config, v string) error {
		n, err := strconv.Atoi(v)
		*f(c) = n
		return err
	}
}

func boolSetter(f func(*Config) *bool) func(*Config, string) error {
	return func(c *Config, v string) error {
		b, err := strconv.ParseBool(v)
		*f(c) = b
		return err
	}
}

func splitList(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Load builds the effective configuration from defaults, an optional YAML file
// and the environment, then applies derived defaults and validates it.
func Load(environ []string) (*Config, error) {
	env := map[string]string{}
	for _, kv := range environ {
		k, v, ok := strings.Cut(kv, "=")
		if ok && strings.HasPrefix(k, envPrefix) {
			env[k] = v
		}
	}
	var unknown []string
	for k := range env {
		if _, ok := envSetters[k]; !ok {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, fmt.Errorf("unknown environment variables: %s", strings.Join(unknown, ", "))
	}

	cfg := Default()
	if path := env["FLOWSHIELD_CONFIG_FILE"]; path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("reading config file: %w", err)
		}
		if err := decodeYAML(data, &cfg); err != nil {
			return nil, fmt.Errorf("config file %s: %w", path, err)
		}
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if env[k] == "" {
			continue
		}
		if err := envSetters[k](&cfg, env[k]); err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
	}
	if cfg.Admin.Token == "" && cfg.Admin.TokenFile != "" {
		b, err := os.ReadFile(cfg.Admin.TokenFile)
		if err != nil {
			return nil, fmt.Errorf("reading admin token file: %w", err)
		}
		cfg.Admin.Token = strings.TrimSpace(string(b))
	}
	for i := range cfg.Upstreams {
		upstreamDefaults(&cfg.Upstreams[i], cfg.Limits.MaxConcurrency)
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// decodeYAML decodes strictly: unknown fields are errors.
func decodeYAML(data []byte, cfg *Config) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(cfg); err != nil && !errors.Is(err, io.EOF) { // empty file = defaults
		return err
	}
	return nil
}
