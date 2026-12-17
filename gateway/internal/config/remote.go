package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Configuration distribution (docs/architecture/04-control-plane.md, ADR-0017).
//
// The control plane manages only the routing part of the configuration:
// upstreams, routes, workloads, policies, budgets, the default workload and
// the unmatched-route behaviour. Everything else — listeners, admin, TLS,
// security (allowed upstream hosts, trusted proxies, allowed hosts), logging
// and gateway-wide limits — stays gateway-local. Those local settings are the
// safety ceilings of ADR-0004 §4: a remote snapshot is merged into them and
// validated with the same rules as a local file, so it can never widen them.

// SnapshotSchemaMajor is the snapshot schema major version this gateway
// understands. Snapshots with another major version are rejected.
const SnapshotSchemaMajor = "1"

// MaxSnapshotBytes bounds a snapshot document (memory safety).
const MaxSnapshotBytes = 8 << 20

// RemoteConfig is the routing configuration carried by a snapshot. Field
// names and value formats are those of the YAML file (durations as "250ms",
// byte sizes as integers or "1MiB"); unknown fields are rejected.
type RemoteConfig struct {
	Upstreams       []UpstreamConfig `yaml:"upstreams" json:"upstreams"`
	Routes          []RouteConfig    `yaml:"routes" json:"routes,omitempty"`
	Workloads       []WorkloadConfig `yaml:"workloads" json:"workloads,omitempty"`
	Policies        []PolicyConfig   `yaml:"policies" json:"policies,omitempty"`
	Budgets         []BudgetConfig   `yaml:"budgets" json:"budgets,omitempty"`
	DefaultWorkload string           `yaml:"default_workload" json:"default_workload,omitempty"`
	UnmatchedRoute  string           `yaml:"unmatched_route" json:"unmatched_route,omitempty"`
}

// SnapshotApplication identifies an application version contained in a snapshot.
type SnapshotApplication struct {
	Name    string `json:"name"`
	Version int    `json:"version"`
}

// Snapshot is the envelope served by the control plane. Revision is the
// lowercase hex SHA-256 of the exact bytes of Config, so corruption or
// truncation in transit (or on disk) is detected before anything is applied.
type Snapshot struct {
	SchemaVersion string                `json:"schema_version"`
	Revision      string                `json:"revision"`
	GeneratedAt   string                `json:"generated_at,omitempty"`
	Applications  []SnapshotApplication `json:"applications"`
	Config        json.RawMessage       `json:"config"`
}

// ParseSnapshot decodes an envelope and verifies its schema version and hash.
func ParseSnapshot(data []byte) (*Snapshot, error) {
	if len(data) > MaxSnapshotBytes {
		return nil, fmt.Errorf("snapshot exceeds %d bytes", MaxSnapshotBytes)
	}
	var s Snapshot
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("snapshot envelope: %w", err)
	}
	major, _, _ := strings.Cut(s.SchemaVersion, ".")
	if major != SnapshotSchemaMajor {
		return nil, fmt.Errorf("unsupported snapshot schema_version %q (this gateway supports %s.x)", s.SchemaVersion, SnapshotSchemaMajor)
	}
	if len(s.Config) == 0 {
		return nil, errors.New("snapshot has no config")
	}
	sum := sha256.Sum256(s.Config)
	if got := hex.EncodeToString(sum[:]); !strings.EqualFold(got, s.Revision) {
		return nil, fmt.Errorf("snapshot hash mismatch: revision %q, content %s", s.Revision, got)
	}
	return &s, nil
}

// DecodeRemote strictly decodes the routing configuration of a snapshot.
func DecodeRemote(raw []byte) (*RemoteConfig, error) {
	var rc RemoteConfig
	// JSON is valid YAML; decoding through yaml.v3 gives the snapshot exactly
	// the value formats (durations, byte sizes) of the configuration file.
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&rc); err != nil {
		return nil, fmt.Errorf("snapshot config: %w", err)
	}
	return &rc, nil
}

// WithRemote returns the effective configuration: a copy of the local
// configuration whose routing part is replaced by rc, with derived defaults
// applied and the whole validated. local is not modified.
func WithRemote(local *Config, rc *RemoteConfig) (*Config, error) {
	c := *local // local slices and pointers are shared read-only
	c.Upstreams = append([]UpstreamConfig(nil), rc.Upstreams...)
	c.Routes = rc.Routes
	c.Workloads = rc.Workloads
	c.Policies = rc.Policies
	c.Budgets = rc.Budgets
	c.Limits.DefaultWorkload = rc.DefaultWorkload
	c.UnmatchedRoute = rc.UnmatchedRoute
	var errs []error
	if len(c.Upstreams) == 0 {
		errs = append(errs, errors.New("snapshot: at least one upstream is required"))
	}
	for i := range c.Upstreams {
		upstreamDefaults(&c.Upstreams[i])
		// Gateway-local files are not the control plane's to choose.
		if c.Upstreams[i].TLS.CAFile != "" {
			errs = append(errs, fmt.Errorf("snapshot: upstreams[%d] (%s): tls.ca_file is gateway-local and cannot be set remotely", i, c.Upstreams[i].Name))
		}
	}
	if err := c.Validate(); err != nil {
		errs = append(errs, err)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return &c, nil
}

// LoadSnapshot parses, verifies, decodes and merges a snapshot document.
func LoadSnapshot(local *Config, data []byte) (*Snapshot, *Config, error) {
	s, err := ParseSnapshot(data)
	if err != nil {
		return nil, nil, err
	}
	rc, err := DecodeRemote(s.Config)
	if err != nil {
		return s, nil, err
	}
	eff, err := WithRemote(local, rc)
	if err != nil {
		return s, nil, err
	}
	return s, eff, nil
}

func controlPlaneDefaults(cp *ControlPlaneConfig) {
	if !cp.Enabled() {
		return
	}
	if cp.PollInterval == 0 {
		cp.PollInterval = 10 * time.Second
	}
	if cp.Timeout == 0 {
		cp.Timeout = 5 * time.Second
	}
	if cp.InstanceID == "" {
		if h, err := os.Hostname(); err == nil {
			cp.InstanceID = h
		}
	}
}

func (c *Config) validateControlPlane(add func(string, ...any)) {
	cp := c.ControlPlane
	if !cp.Enabled() {
		return
	}
	u, err := url.Parse(cp.URL)
	switch {
	case err != nil || u.Host == "":
		add("control_plane.url %q is not a valid URL", cp.URL)
	case u.Scheme != "https" && u.Scheme != "http":
		add("control_plane.url scheme must be http or https")
	case u.Scheme == "http" && c.Mode != ModeDevelopment:
		add("control_plane.url must use https outside development mode (the gateway credential and the configuration travel on it)")
	case u.User != nil || u.RawQuery != "" || u.Fragment != "":
		add("control_plane.url must not contain credentials, a query or a fragment")
	}
	if len(cp.Token) < 16 {
		add("control plane token (FLOWSHIELD_CONTROL_PLANE_TOKEN[_FILE]) is required and must be at least 16 characters")
	}
	if cp.PollInterval < time.Second || cp.PollInterval > time.Hour {
		add("control_plane.poll_interval must be in [1s, 1h]")
	}
	if cp.Timeout < 100*time.Millisecond || cp.Timeout > time.Minute {
		add("control_plane.timeout must be in [100ms, 1m]")
	}
	if cp.InstanceID == "" || len(cp.InstanceID) > 128 || strings.ContainsAny(cp.InstanceID, " \t\r\n/") {
		add("control_plane.instance_id must be 1-128 characters without spaces or slashes")
	}
	if cp.CAFile != "" {
		if _, err := os.Stat(cp.CAFile); err != nil {
			add("control_plane.ca_file: %v", err)
		}
	}
	// Remote upstream destinations must be bounded by a local allowlist
	// outside development mode: the control plane must not be able to point
	// the gateway at arbitrary hosts (ADR-0004 §4, threat T-03).
	if c.Mode != ModeDevelopment && len(c.Security.AllowedUpstreamHosts) == 0 {
		add("security.allowed_upstream_hosts must be set when control_plane.url is configured (production mode)")
	}
}
