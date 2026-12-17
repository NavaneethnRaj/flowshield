// Package cpsync keeps a gateway's routing configuration in sync with the
// FlowShield control plane (docs/architecture/04-control-plane.md §4,
// ADR-0004, ADR-0017).
//
// The gateway pulls; the control plane never connects to gateways. Every
// exchange happens in this package's goroutine, never on the request path.
//
//   - register:  POST /api/v1/gateway/register   (instance, version, schema)
//   - poll:      GET  /api/v1/gateway/config     (If-None-Match: "<revision>")
//     200 → verify hash, validate, apply atomically, persist last-known-good, ack
//     304 → unchanged; 204 → nothing published for this gateway yet
//   - ack:       POST /api/v1/gateway/ack        (applied | rejected + error)
//   - heartbeat: POST /api/v1/gateway/heartbeat  (active revision, status)
//
// Failure behaviour: any error keeps the active configuration. Polling backs
// off exponentially (capped at 60 s). An invalid snapshot is rejected and
// reported, and is not downloaded again (its revision becomes the ETag).
package cpsync

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"flowshield/gateway/internal/config"
	"flowshield/gateway/internal/gateway"
	"flowshield/gateway/internal/telemetry"
)

// Target is the gateway as seen by the synchroniser.
type Target interface {
	LocalConfig() *config.Config
	Apply(cfg *config.Config, st gateway.ConfigState) error
	ConfigState() gateway.ConfigState
	RecordReloadRejected(source string)
	Metrics() *telemetry.Metrics
	SetSyncStatus(func() any)
	ConfirmSource(revision, source string)
}

// MaxBackoff caps the retry interval while the control plane is unreachable.
const MaxBackoff = 60 * time.Second

// Status is the synchroniser's state (admin GET /config).
type Status struct {
	ControlPlaneURL     string    `json:"control_plane_url"`
	InstanceID          string    `json:"instance_id"`
	Registered          bool      `json:"registered"`
	LastAttempt         time.Time `json:"last_attempt,omitzero"`
	LastSuccess         time.Time `json:"last_success,omitzero"`
	ConsecutiveFailures int       `json:"consecutive_failures"`
	LastError           string    `json:"last_error,omitempty"`
	LastSeenRevision    string    `json:"last_seen_revision,omitempty"`
	LastRejected        string    `json:"last_rejected_revision,omitempty"`
	LastRejectError     string    `json:"last_reject_error,omitempty"`
	CacheFile           string    `json:"cache_file,omitempty"`
	NextPollIn          string    `json:"next_poll_in,omitempty"`
}

type ack struct {
	InstanceID string `json:"instance_id"`
	Revision   string `json:"revision"`
	Result     string `json:"result"` // applied | rejected
	Error      string `json:"error,omitempty"`
}

// Client is the control-plane synchroniser of one gateway.
type Client struct {
	cfg     config.ControlPlaneConfig
	base    string
	target  Target
	log     *slog.Logger
	version string
	http    *http.Client
	metrics *telemetry.Metrics
	started time.Time
	now     func() time.Time

	mu         sync.Mutex
	st         Status
	pendingAck *ack
	nextPoll   time.Time
}

// New creates a synchroniser. It does not contact the control plane.
func New(cfg config.ControlPlaneConfig, target Target, log *slog.Logger, version string) (*Client, error) {
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if cfg.CAFile != "" {
		pem, err := os.ReadFile(cfg.CAFile)
		if err != nil {
			return nil, fmt.Errorf("control plane ca_file: %w", err)
		}
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, errors.New("control plane ca_file contains no PEM certificates")
		}
		tlsCfg.RootCAs = pool
	}
	c := &Client{
		cfg: cfg, base: strings.TrimRight(cfg.URL, "/") + "/api/v1/gateway", target: target, log: log,
		version: version, metrics: target.Metrics(), started: time.Now(), now: time.Now,
		http: &http.Client{
			Timeout: cfg.Timeout,
			Transport: &http.Transport{Proxy: nil, TLSClientConfig: tlsCfg, MaxIdleConns: 2,
				IdleConnTimeout: 2 * cfg.PollInterval, ResponseHeaderTimeout: cfg.Timeout},
			// Never follow redirects: the credential must only go to the configured URL.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	c.st = Status{ControlPlaneURL: cfg.URL, InstanceID: cfg.InstanceID, CacheFile: cfg.CacheFile}
	target.SetSyncStatus(func() any { return c.Status() })
	return c, nil
}

// Status returns a copy of the synchroniser state.
func (c *Client) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	s := c.st
	if !c.nextPoll.IsZero() {
		s.NextPollIn = time.Until(c.nextPoll).Round(time.Millisecond).String()
	}
	return s
}

// LoadCache applies the persisted last-known-good snapshot, if any. Called
// once at startup, before traffic, so a restart while the control plane is
// down resumes with the last configuration this gateway applied.
func (c *Client) LoadCache() error {
	if c.cfg.CacheFile == "" {
		return nil
	}
	data, err := os.ReadFile(c.cfg.CacheFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading last-known-good cache: %w", err)
	}
	snap, eff, err := config.LoadSnapshot(c.target.LocalConfig(), data)
	if err != nil {
		c.target.RecordReloadRejected(gateway.SourceCache)
		return fmt.Errorf("last-known-good cache %s is not usable: %w", c.cfg.CacheFile, err)
	}
	if err := c.target.Apply(eff, gateway.ConfigState{Source: gateway.SourceCache, Revision: snap.Revision,
		Applications: snap.Applications}); err != nil {
		return err
	}
	c.mu.Lock()
	c.st.LastSeenRevision = snap.Revision
	c.mu.Unlock()
	c.log.Info("configuration loaded from last-known-good cache", "revision", snap.Revision, "file", c.cfg.CacheFile)
	return nil
}

// Run synchronises until ctx ends.
func (c *Client) Run(ctx context.Context) {
	delay := time.Duration(0)
	for {
		c.mu.Lock()
		c.nextPoll = c.now().Add(delay)
		c.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		err := c.Sync(ctx)
		c.mu.Lock()
		fails := c.st.ConsecutiveFailures
		c.mu.Unlock()
		delay = c.interval(err, fails)
	}
}

// interval: the poll interval ±10 % jitter; on failure exponential back-off
// from the poll interval, capped at MaxBackoff.
func (c *Client) interval(err error, fails int) time.Duration {
	base := c.cfg.PollInterval
	if err != nil {
		d := base
		for i := 1; i < fails && d < MaxBackoff; i++ {
			d *= 2
		}
		base = min(d, max(MaxBackoff, c.cfg.PollInterval))
	}
	jitter := time.Duration((rand.Float64()*0.2 - 0.1) * float64(base))
	return base + jitter
}

// Sync performs one cycle: register (until it succeeds), pending ack,
// poll and apply, heartbeat. It returns the poll error, if any.
func (c *Client) Sync(ctx context.Context) error {
	c.mu.Lock()
	c.st.LastAttempt = c.now()
	registered := c.st.Registered
	c.mu.Unlock()
	if !registered {
		if err := c.register(ctx); err != nil {
			return c.failed("register", err)
		}
	}
	c.flushAck(ctx)
	if err := c.poll(ctx); err != nil {
		return c.failed("config", err)
	}
	if err := c.heartbeat(ctx); err != nil {
		return c.failed("heartbeat", err)
	}
	c.mu.Lock()
	c.st.ConsecutiveFailures, c.st.LastError, c.st.LastSuccess = 0, "", c.now()
	c.mu.Unlock()
	c.metrics.ConfigLastSync.Set(float64(c.now().Unix()))
	return nil
}

func (c *Client) failed(step string, err error) error {
	c.mu.Lock()
	c.st.ConsecutiveFailures++
	c.st.LastError = step + ": " + err.Error()
	n := c.st.ConsecutiveFailures
	c.mu.Unlock()
	c.metrics.ConfigSync.WithLabelValues("error").Inc()
	if n == 1 || n%10 == 0 { // avoid a log line per retry during long outages
		c.log.Warn("control plane synchronisation failed; keeping the active configuration",
			"step", step, "error", err, "consecutive_failures", n, "active_revision", c.target.ConfigState().Revision)
	}
	return err
}

func (c *Client) register(ctx context.Context) error {
	cs := c.target.ConfigState()
	host, _ := os.Hostname()
	body := map[string]any{"instance_id": c.cfg.InstanceID, "gateway_version": c.version, "hostname": host,
		"schema_versions": []string{config.SnapshotSchemaMajor}, "active_revision": cs.Revision, "config_source": cs.Source}
	resp, err := c.do(ctx, http.MethodPost, "/register", body, "")
	if err != nil {
		return err
	}
	defer drain(resp)
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return statusError(resp)
	}
	c.mu.Lock()
	c.st.Registered = true
	c.mu.Unlock()
	c.log.Info("registered with control plane", "url", c.cfg.URL, "instance_id", c.cfg.InstanceID)
	return nil
}

func (c *Client) poll(ctx context.Context) error {
	c.mu.Lock()
	etag := c.st.LastSeenRevision
	c.mu.Unlock()
	resp, err := c.do(ctx, http.MethodGet, "/config", nil, etag)
	if err != nil {
		return err
	}
	defer drain(resp)
	switch resp.StatusCode {
	case http.StatusNotModified:
		c.metrics.ConfigSync.WithLabelValues("not_modified").Inc()
		// The published revision is the one we sent; if it is also the
		// active one (e.g. loaded from the cache), the control plane confirms it.
		c.target.ConfirmSource(etag, gateway.SourceControlPlane)
		return nil
	case http.StatusNoContent: // nothing published for this gateway yet
		c.metrics.ConfigSync.WithLabelValues("not_modified").Inc()
		return nil
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		c.mu.Lock()
		c.st.Registered = false // re-register once the credential is fixed
		c.mu.Unlock()
		return statusError(resp)
	default:
		return statusError(resp)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, config.MaxSnapshotBytes+1))
	if err != nil {
		return fmt.Errorf("reading snapshot: %w", err)
	}
	c.apply(data, strings.Trim(resp.Header.Get("ETag"), `"`))
	return nil
}

// apply validates and applies a downloaded snapshot. A rejected snapshot is
// reported (ack) and remembered, never retried; the active configuration stays.
func (c *Client) apply(data []byte, etag string) {
	snap, eff, err := config.LoadSnapshot(c.target.LocalConfig(), data)
	rev := etag // a corrupt envelope has no trustworthy revision of its own
	if snap != nil {
		rev = snap.Revision
	}
	if err == nil && rev == c.target.ConfigState().Revision {
		c.metrics.ConfigSync.WithLabelValues("not_modified").Inc()
		c.target.ConfirmSource(rev, gateway.SourceControlPlane)
		c.remember(rev, "", "")
		return
	}
	if err == nil {
		err = c.target.Apply(eff, gateway.ConfigState{Source: gateway.SourceControlPlane, Revision: rev,
			Applications: snap.Applications})
	} else {
		c.target.RecordReloadRejected(gateway.SourceControlPlane)
	}
	if err != nil {
		c.metrics.ConfigSync.WithLabelValues("invalid").Inc()
		msg := truncate(err.Error(), 4000)
		c.log.Error("configuration from control plane rejected; keeping the active configuration",
			"revision", rev, "error", msg, "active_revision", c.target.ConfigState().Revision)
		c.remember(rev, rev, msg)
		c.queueAck(ack{InstanceID: c.cfg.InstanceID, Revision: rev, Result: "rejected", Error: msg})
		return
	}
	c.metrics.ConfigSync.WithLabelValues("updated").Inc()
	c.remember(rev, "", "")
	if err := c.persist(data); err != nil {
		c.log.Warn("could not persist last-known-good configuration", "file", c.cfg.CacheFile, "error", err)
	}
	c.queueAck(ack{InstanceID: c.cfg.InstanceID, Revision: rev, Result: "applied"})
}

func (c *Client) remember(seen, rejected, rejErr string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if seen != "" {
		c.st.LastSeenRevision = seen
	}
	if rejected != "" {
		c.st.LastRejected, c.st.LastRejectError = rejected, rejErr
	}
}

func (c *Client) queueAck(a ack) {
	c.mu.Lock()
	c.pendingAck = &a // only the latest outcome matters (bounded)
	c.mu.Unlock()
}

func (c *Client) flushAck(ctx context.Context) {
	c.mu.Lock()
	a := c.pendingAck
	c.mu.Unlock()
	if a == nil {
		return
	}
	resp, err := c.do(ctx, http.MethodPost, "/ack", a, "")
	if err != nil {
		return // retried next cycle
	}
	drain(resp)
	if resp.StatusCode < 300 {
		c.mu.Lock()
		if c.pendingAck == a {
			c.pendingAck = nil
		}
		c.mu.Unlock()
	}
}

func (c *Client) heartbeat(ctx context.Context) error {
	c.flushAck(ctx) // the ack of a snapshot applied in this cycle
	cs := c.target.ConfigState()
	st := c.Status()
	status := "ok"
	if !cs.Configured {
		status = "not_configured"
	} else if st.LastRejected != "" && st.LastRejected == st.LastSeenRevision {
		status = "degraded" // running an older configuration than the published one
	}
	body := map[string]any{"instance_id": c.cfg.InstanceID, "gateway_version": c.version,
		"active_revision": cs.Revision, "config_source": cs.Source, "status": status,
		"last_error": st.LastRejectError, "uptime_seconds": int64(time.Since(c.started).Seconds())}
	resp, err := c.do(ctx, http.MethodPost, "/heartbeat", body, "")
	if err != nil {
		return err
	}
	defer drain(resp)
	if resp.StatusCode >= 300 {
		return statusError(resp)
	}
	return nil
}

// persist writes the snapshot atomically (temp file, fsync, rename), so a
// crash never leaves a truncated last-known-good file.
func (c *Client) persist(data []byte) error {
	if c.cfg.CacheFile == "" {
		return nil
	}
	dir := filepath.Dir(c.cfg.CacheFile)
	f, err := os.CreateTemp(dir, ".lkg-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // no-op after a successful rename
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, c.cfg.CacheFile)
}

func (c *Client) do(ctx context.Context, method, path string, body any, etag string) (*http.Response, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.Token)
	req.Header.Set("X-FlowShield-Instance", c.cfg.InstanceID)
	req.Header.Set("User-Agent", "flowshield-gateway/"+c.version)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if etag != "" {
		req.Header.Set("If-None-Match", `"`+etag+`"`)
	}
	return c.http.Do(req)
}

func drain(resp *http.Response) {
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	_ = resp.Body.Close()
}

// statusError describes an unexpected response without echoing large bodies.
func statusError(resp *http.Response) error {
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	return fmt.Errorf("control plane answered %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
