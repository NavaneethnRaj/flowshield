package cpsync

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"flowshield/gateway/internal/config"
	"flowshield/gateway/internal/gateway"
)

const token = "gw-token-0123456789abcdef"

// fakeCP is a minimal control plane: it serves one snapshot and records calls.
type fakeCP struct {
	*httptest.Server
	mu        sync.Mutex
	snapshot  []byte
	revision  string
	down      bool
	calls     map[string]int
	acks      []ack
	heartbeat map[string]any
	authFail  bool
}

func newFakeCP(t *testing.T) *fakeCP {
	f := &fakeCP{calls: map[string]int{}}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		path := strings.TrimPrefix(r.URL.Path, "/api/v1/gateway")
		f.calls[path]++
		if f.down {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if f.authFail || r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch path {
		case "/register":
			w.WriteHeader(http.StatusOK)
		case "/config":
			if f.snapshot == nil {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			if r.Header.Get("If-None-Match") == `"`+f.revision+`"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"`+f.revision+`"`)
			w.Write(f.snapshot)
		case "/ack":
			var a ack
			json.NewDecoder(r.Body).Decode(&a)
			f.acks = append(f.acks, a)
		case "/heartbeat":
			json.NewDecoder(r.Body).Decode(&f.heartbeat)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeCP) publish(t *testing.T, cfg string) string {
	sum := sha256.Sum256([]byte(cfg))
	rev := hex.EncodeToString(sum[:])
	b, err := json.Marshal(map[string]any{"schema_version": "1", "revision": rev, "generated_at": "2026-12-17T00:00:00Z",
		"applications": []any{map[string]any{"name": "shop", "version": 3}}, "config": json.RawMessage(cfg)})
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.snapshot, f.revision = b, rev
	f.mu.Unlock()
	return rev
}

func (f *fakeCP) set(fn func(f *fakeCP)) { f.mu.Lock(); fn(f); f.mu.Unlock() }
func (f *fakeCP) count(p string) int     { f.mu.Lock(); defer f.mu.Unlock(); return f.calls[p] }
func (f *fakeCP) lastAck() ack {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.acks) == 0 {
		return ack{}
	}
	return f.acks[len(f.acks)-1]
}

type env struct {
	g    *gateway.Gateway
	c    *Client
	cp   *fakeCP
	url  string
	file string
}

func upstream(t *testing.T, body string) string {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }))
	t.Cleanup(srv.Close)
	return srv.URL
}

func newEnv(t *testing.T, cp *fakeCP, cacheFile string) *env {
	t.Helper()
	cfg, err := config.Load([]string{"FLOWSHIELD_LISTEN=127.0.0.1:0", "FLOWSHIELD_ADMIN_LISTEN=127.0.0.1:0",
		"FLOWSHIELD_MODE=development", "FLOWSHIELD_CONTROL_PLANE_URL=" + cp.URL, "FLOWSHIELD_CONTROL_PLANE_TOKEN=" + token,
		"FLOWSHIELD_GATEWAY_INSTANCE_ID=gw-test", "FLOWSHIELD_CONFIG_CACHE_FILE=" + cacheFile})
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	g, err := gateway.New(cfg, log, "test")
	if err != nil {
		t.Fatal(err)
	}
	c, err := New(cfg.ControlPlane, g, log, "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.LoadCache(); err != nil {
		t.Logf("cache: %v", err)
	}
	if err := g.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		g.Shutdown(ctx)
	})
	return &env{g: g, c: c, cp: cp, url: "http://" + g.ProxyAddr(), file: cacheFile}
}

func (e *env) get(t *testing.T, path string) (int, string) {
	t.Helper()
	resp, err := http.Get(e.url + path)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp.StatusCode, string(b)
}

func cfgFor(url string) string {
	return fmt.Sprintf(`{"upstreams":[{"name":"shop.api","url":%q,"concurrency":{"algorithm":"fixed","max_limit":50}}],`+
		`"routes":[{"name":"shop._default","path_prefix":"/","upstream":"shop.api"}]}`, url)
}

// Full protocol: register, pull, apply, persist, ack, heartbeat, then 304s.
func TestSyncAppliesPersistsAndAcknowledges(t *testing.T) {
	cp := newFakeCP(t)
	e := newEnv(t, cp, filepath.Join(t.TempDir(), "lkg.json"))
	ctx := context.Background()

	if err := e.c.Sync(ctx); err != nil { // nothing published yet: 204
		t.Fatal(err)
	}
	if code, _ := e.get(t, "/"); code != 503 {
		t.Fatalf("still unconfigured: %d", code)
	}
	rev := cp.publish(t, cfgFor(upstream(t, "v1")))
	if err := e.c.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if code, body := e.get(t, "/"); code != 200 || body != "v1" {
		t.Fatalf("after sync: %d %q", code, body)
	}
	st := e.g.ConfigState()
	if st.Source != gateway.SourceControlPlane || st.Revision != rev || st.Applications[0].Version != 3 {
		t.Fatalf("config state: %+v", st)
	}
	if a := cp.lastAck(); a.Result != "applied" || a.Revision != rev || a.InstanceID != "gw-test" {
		t.Fatalf("ack: %+v", a)
	}
	if hb := cp.heartbeat; hb["active_revision"] != rev || hb["status"] != "ok" {
		t.Fatalf("heartbeat: %v", hb)
	}
	if b, err := os.ReadFile(e.file); err != nil || !strings.Contains(string(b), rev) {
		t.Fatalf("last-known-good not persisted: %v", err)
	}
	if fi, _ := os.Stat(e.file); fi.Mode().Perm() != 0o600 {
		t.Fatalf("cache file mode %v", fi.Mode().Perm())
	}
	if cp.count("/register") != 1 {
		t.Fatal("register once")
	}
	if err := e.c.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	acks := len(cp.acks)
	if err := e.c.Sync(ctx); err != nil || len(cp.acks) != acks {
		t.Fatalf("unchanged revision must be a 304 without a new ack: %v", err)
	}
}

// An invalid snapshot is rejected and reported; the active configuration
// keeps serving; the same revision is not downloaded again.
func TestSyncRejectsInvalidSnapshotAndKeepsServing(t *testing.T) {
	cp := newFakeCP(t)
	e := newEnv(t, cp, filepath.Join(t.TempDir(), "lkg.json"))
	ctx := context.Background()
	cp.publish(t, cfgFor(upstream(t, "good")))
	if err := e.c.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	good := e.g.ConfigState().Revision
	bad := cp.publish(t, `{"upstreams":[{"name":"x","url":"http://169.254.169.254/"}]}`)
	if err := e.c.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if a := cp.lastAck(); a.Result != "rejected" || a.Revision != bad || !strings.Contains(a.Error, "link-local") {
		t.Fatalf("rejection ack: %+v", a)
	}
	if e.g.ConfigState().Revision != good {
		t.Fatal("active configuration must not change")
	}
	if code, body := e.get(t, "/"); code != 200 || body != "good" {
		t.Fatalf("must keep serving the last good configuration: %d %q", code, body)
	}
	if hb := cp.heartbeat; hb["status"] != "degraded" {
		t.Fatalf("heartbeat must report degraded: %v", hb)
	}
	downloads := cp.count("/config")
	e.c.Sync(ctx)
	if cp.count("/config") != downloads+1 || len(cp.acks) != 2 {
		t.Fatalf("rejected revision must be answered by 304 (ETag) and not re-acked: acks=%d", len(cp.acks))
	}
	// A corrupted body (hash mismatch) is rejected too.
	cp.set(func(f *fakeCP) {
		f.snapshot = []byte(strings.Replace(string(f.snapshot), "169.254.169.254", "10.0.0.1", 1))
		f.revision = "other"
	})
	e.c.Sync(ctx)
	if a := cp.lastAck(); a.Result != "rejected" || !strings.Contains(a.Error, "hash mismatch") {
		t.Fatalf("corrupt snapshot ack: %+v", a)
	}
}

// Control plane down: the gateway keeps its configuration, counts the
// failures and backs off exponentially up to the cap.
func TestSyncFailureKeepsConfigurationAndBacksOff(t *testing.T) {
	cp := newFakeCP(t)
	e := newEnv(t, cp, "")
	ctx := context.Background()
	cp.publish(t, cfgFor(upstream(t, "ok")))
	if err := e.c.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	cp.set(func(f *fakeCP) { f.down = true })
	for i := 0; i < 3; i++ {
		if err := e.c.Sync(ctx); err == nil {
			t.Fatal("expected failure")
		}
	}
	if code, _ := e.get(t, "/"); code != 200 {
		t.Fatalf("must keep serving while the control plane is down: %d", code)
	}
	if st := e.c.Status(); st.ConsecutiveFailures != 3 || st.LastError == "" {
		t.Fatalf("status: %+v", st)
	}
	poll := e.c.cfg.PollInterval
	if d := e.c.interval(nil, 0); d < poll*9/10 || d > poll*11/10 {
		t.Fatalf("healthy interval %v", d)
	}
	if d := e.c.interval(fmt.Errorf("x"), 3); d < 4*poll*9/10 {
		t.Fatalf("backoff after 3 failures too short: %v", d)
	}
	if d := e.c.interval(fmt.Errorf("x"), 50); d > MaxBackoff*11/10 {
		t.Fatalf("backoff must be capped: %v", d)
	}
	cp.set(func(f *fakeCP) { f.down = false })
	if err := e.c.Sync(ctx); err != nil || e.c.Status().ConsecutiveFailures != 0 {
		t.Fatalf("recovery: %v", err)
	}
}

// Restart while the control plane is down: the last-known-good snapshot is
// loaded from the cache file; a corrupted cache is ignored (fail closed).
func TestLastKnownGoodSurvivesRestart(t *testing.T) {
	cp := newFakeCP(t)
	file := filepath.Join(t.TempDir(), "lkg.json")
	e := newEnv(t, cp, file)
	rev := cp.publish(t, cfgFor(upstream(t, "persisted")))
	if err := e.c.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	cp.set(func(f *fakeCP) { f.down = true })

	e2 := newEnv(t, cp, file) // "restart"
	if st := e2.g.ConfigState(); st.Source != gateway.SourceCache || st.Revision != rev {
		t.Fatalf("restart must use the cache: %+v", st)
	}
	if code, body := e2.get(t, "/"); code != 200 || body != "persisted" {
		t.Fatalf("served from cache: %d %q", code, body)
	}
	if err := e2.c.Sync(context.Background()); err == nil {
		t.Fatal("control plane is down")
	}
	if code, _ := e2.get(t, "/"); code != 200 {
		t.Fatal("still serving")
	}
	cp.set(func(f *fakeCP) { f.down = false }) // back: same revision → confirmed, not reapplied
	if err := e2.c.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st := e2.g.ConfigState(); st.Source != gateway.SourceControlPlane || st.Revision != rev {
		t.Fatalf("revision confirmed by the control plane must switch the source: %+v", st)
	}
	cp.set(func(f *fakeCP) { f.down = true })

	data, _ := os.ReadFile(file)
	os.WriteFile(file, data[:len(data)/2], 0o600) // truncated (e.g. disk full)
	e3 := newEnv(t, cp, file)
	if st := e3.g.ConfigState(); st.Configured {
		t.Fatalf("a corrupt cache must not be applied: %+v", st)
	}
	if code, _ := e3.get(t, "/"); code != 503 {
		t.Fatalf("fail closed without a valid configuration: %d", code)
	}
}

// A revoked credential is reported and registration is retried later.
func TestSyncUnauthorized(t *testing.T) {
	cp := newFakeCP(t)
	e := newEnv(t, cp, "")
	cp.set(func(f *fakeCP) { f.authFail = true })
	if err := e.c.Sync(context.Background()); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected 401: %v", err)
	}
	if e.c.Status().Registered {
		t.Fatal("not registered")
	}
	if strings.Contains(e.c.Status().LastError, token) {
		t.Fatal("the credential must never appear in status or logs")
	}
}
