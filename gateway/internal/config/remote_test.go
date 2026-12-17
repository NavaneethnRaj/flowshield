package config

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// schemaDir locates the shared configuration schema (configs/schema/v1):
// FLOWSHIELD_SCHEMA_DIR (Docker test stage) or the repository checkout.
func schemaDir(t *testing.T) string {
	t.Helper()
	for _, d := range []string{os.Getenv("FLOWSHIELD_SCHEMA_DIR"), "../../../configs/schema/v1"} {
		if d == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(d, "fixtures")); err == nil {
			return d
		}
	}
	if os.Getenv("FLOWSHIELD_REQUIRE_SCHEMA") != "" {
		t.Fatal("shared schema fixtures not found (FLOWSHIELD_SCHEMA_DIR)")
	}
	t.Skip("shared schema fixtures not available")
	return ""
}

// The gateway-local configuration fixtures are validated against: built-in
// defaults (production mode, no upstream allowlist), as assumed by the
// control plane's validator.
func fixtureLocal(t *testing.T) *Config {
	t.Helper()
	c := Default()
	c.Security.AllowedUpstreamHosts = nil
	return &c
}

// Cross-validation (ADR-0002 consequence, roadmap risk "schema drift"): the
// same fixtures are run by the control plane's pytest suite; both validators
// must agree on every file.
func TestSharedSnapshotFixtures(t *testing.T) {
	dir := filepath.Join(schemaDir(t), "fixtures")
	local := fixtureLocal(t)
	local.Mode = ModeProduction
	n := 0
	for _, kind := range []string{"valid", "invalid"} {
		files, _ := filepath.Glob(filepath.Join(dir, kind, "*.json"))
		if len(files) == 0 {
			t.Fatalf("no %s fixtures", kind)
		}
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			_, err = validateRemoteBytes(local, data)
			switch {
			case kind == "valid" && err != nil:
				t.Errorf("%s: expected valid, got: %v", filepath.Base(f), err)
			case kind == "invalid" && err == nil:
				t.Errorf("%s: expected invalid, was accepted", filepath.Base(f))
			}
			n++
		}
	}
	t.Logf("%d shared fixtures checked", n)
}

// The local allowlist applies to remote upstreams (safety ceiling).
func TestRemoteUpstreamMustPassLocalAllowlist(t *testing.T) {
	local := fixtureLocal(t)
	local.Security.AllowedUpstreamHosts = []string{"app.internal"}
	if _, err := validateRemoteBytes(local, []byte(`{"upstreams":[{"name":"a","url":"http://app.internal:8000"}]}`)); err != nil {
		t.Fatal(err)
	}
	_, err := validateRemoteBytes(local, []byte(`{"upstreams":[{"name":"a","url":"http://evil.example"}]}`))
	if err == nil || !strings.Contains(err.Error(), "allowed_upstream_hosts") {
		t.Fatalf("remote upstream outside the local allowlist must be rejected: %v", err)
	}
}

func validateRemoteBytes(local *Config, data []byte) (*Config, error) {
	rc, err := DecodeRemote(data)
	if err != nil {
		return nil, err
	}
	return WithRemote(local, rc)
}

func envelope(t *testing.T, cfg string, schema string) []byte {
	sum := sha256.Sum256([]byte(cfg))
	b, err := json.Marshal(map[string]any{"schema_version": schema, "revision": hex.EncodeToString(sum[:]),
		"applications": []any{map[string]any{"name": "a", "version": 1}}, "config": json.RawMessage(cfg)})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseSnapshotVerifiesHashAndSchema(t *testing.T) {
	cfg := `{"upstreams":[{"name":"a","url":"http://app.internal:8000"}]}`
	local := fixtureLocal(t)
	s, eff, err := LoadSnapshot(local, envelope(t, cfg, "1.0"))
	if err != nil || s.Applications[0].Version != 1 || eff.Upstreams[0].RequestTimeout == 0 {
		t.Fatalf("valid snapshot: %v", err)
	}
	if local.Upstreams != nil {
		t.Fatal("merging must not modify the local configuration")
	}
	tampered := strings.Replace(string(envelope(t, cfg, "1")), "app.internal", "evil.internal", 1)
	if _, err := ParseSnapshot([]byte(tampered)); err == nil || !strings.Contains(err.Error(), "hash mismatch") {
		t.Fatalf("tampered config must fail the hash check: %v", err)
	}
	if _, err := ParseSnapshot(envelope(t, cfg, "2.0")); err == nil || !strings.Contains(err.Error(), "schema_version") {
		t.Fatalf("unknown major schema must be rejected: %v", err)
	}
	if _, err := ParseSnapshot([]byte(`{"schema_version":"1","revision":"x","config":{},"extra":1}`)); err == nil {
		t.Fatal("unknown envelope fields must be rejected")
	}
	if _, err := ParseSnapshot(make([]byte, MaxSnapshotBytes+1)); err == nil {
		t.Fatal("oversized snapshot must be rejected")
	}
}

func TestControlPlaneSettingsValidation(t *testing.T) {
	base := []string{"FLOWSHIELD_CONTROL_PLANE_TOKEN=" + strings.Repeat("k", 24)}
	cases := []struct {
		env  []string
		want string
	}{
		{[]string{"FLOWSHIELD_CONTROL_PLANE_URL=http://cp:8090", "FLOWSHIELD_ALLOWED_UPSTREAM_HOSTS=app"}, "https"},
		{[]string{"FLOWSHIELD_CONTROL_PLANE_URL=https://cp:8090"}, "allowed_upstream_hosts"},
		{[]string{"FLOWSHIELD_CONTROL_PLANE_URL=https://u:p@cp:8090", "FLOWSHIELD_ALLOWED_UPSTREAM_HOSTS=app"}, "credentials"},
		{[]string{"FLOWSHIELD_CONTROL_PLANE_URL=https://cp", "FLOWSHIELD_ALLOWED_UPSTREAM_HOSTS=app", "FLOWSHIELD_CONFIG_POLL_INTERVAL=10ms"}, "poll_interval"},
	}
	for _, c := range cases {
		_, err := Load(append(append([]string{}, base...), c.env...))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: want error containing %q, got %v", c.env, c.want, err)
		}
	}
	if _, err := Load([]string{"FLOWSHIELD_CONTROL_PLANE_URL=https://cp", "FLOWSHIELD_ALLOWED_UPSTREAM_HOSTS=app"}); err == nil ||
		!strings.Contains(err.Error(), "token") {
		t.Errorf("missing token must be rejected: %v", err)
	}
	// Development: plain HTTP on the internal network, no upstream yet, defaults applied.
	cfg, err := Load(append(base, "FLOWSHIELD_MODE=development", "FLOWSHIELD_CONTROL_PLANE_URL=http://control-plane:8090",
		"FLOWSHIELD_GATEWAY_INSTANCE_ID=gw-a"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ControlPlane.PollInterval.Seconds() != 10 || len(cfg.Upstreams) != 0 || cfg.ControlPlane.InstanceID != "gw-a" {
		t.Fatalf("control-plane defaults: %+v", cfg.ControlPlane)
	}
}
