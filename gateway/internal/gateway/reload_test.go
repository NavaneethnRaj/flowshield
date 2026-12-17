package gateway

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"flowshield/gateway/internal/config"
	"flowshield/gateway/internal/control"
)

// reload applies a routing configuration the way the control-plane client
// does: merge into the local configuration, validate, apply.
func reload(t *testing.T, g *testGW, rc *config.RemoteConfig, rev string) {
	t.Helper()
	eff, err := config.WithRemote(g.cfg, rc)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Apply(eff, ConfigState{Source: SourceControlPlane, Revision: rev}); err != nil {
		t.Fatal(err)
	}
}

func fixedCC(limit int) *config.ConcurrencyConfig {
	return &config.ConcurrencyConfig{Algorithm: config.AlgorithmFixed, MaxLimit: limit}
}

// Two alternative routing configurations over the same upstream.
func remoteA(url string) *config.RemoteConfig {
	return &config.RemoteConfig{
		Upstreams: []config.UpstreamConfig{{Name: "app", URL: url, Concurrency: fixedCC(500)}},
		Routes: []config.RouteConfig{
			{Name: "api", PathPrefix: "/api/", Upstream: "app", Concurrency: fixedCC(300)},
		},
	}
}

func remoteB(url string) *config.RemoteConfig {
	return &config.RemoteConfig{
		Upstreams: []config.UpstreamConfig{{Name: "app", URL: url, Concurrency: fixedCC(400)}},
		Routes: []config.RouteConfig{
			{Name: "api", PathPrefix: "/api/", Upstream: "app", Concurrency: fixedCC(250)},
			{Name: "other", PathPrefix: "/other/", Upstream: "app", Workload: "batch"},
		},
		Workloads: []config.WorkloadConfig{{Name: "batch", ProtectionPolicy: config.ProtectionPolicy{
			Admission: config.AdmissionQueue, Queue: &config.QueueConfig{MaxLength: 50, MaxWait: time.Second}}}},
	}
}

// Atomic reload under concurrent traffic: no request fails, every permit is
// released exactly once, accounting stays exact and the lifecycle invariant
// holds. Run with -race.
func TestReloadUnderConcurrentLoadIsAtomic(t *testing.T) {
	up := newPathUpstream(t)
	g := startGW(t, up.URL, nil)
	reload(t, g, remoteA(up.URL), "a")

	var stop atomic.Bool
	var ok, bad atomic.Int64
	var wg sync.WaitGroup
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 64}}
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			paths := []string{"/api/x", "/other/y", "/z"}
			for n := 0; !stop.Load(); n++ {
				resp, err := client.Get(g.url + paths[(i+n)%len(paths)])
				if err != nil {
					bad.Add(1)
					continue
				}
				io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					ok.Add(1)
				} else {
					bad.Add(1)
				}
			}
		}(i)
	}
	for i := 0; i < 60; i++ {
		if i%2 == 0 {
			reload(t, g, remoteB(up.URL), "b")
		} else {
			reload(t, g, remoteA(up.URL), "a")
		}
		time.Sleep(5 * time.Millisecond)
	}
	stop.Store(true)
	wg.Wait()
	if bad.Load() != 0 || ok.Load() == 0 {
		t.Fatalf("requests during reloads: ok=%d failed=%d (want no failures)", ok.Load(), bad.Load())
	}
	sn := g.snap()
	for _, l := range sn.limiters {
		if l.InFlight() != 0 {
			t.Fatalf("limiter %s leaked %d permits across reloads", l.Name(), l.InFlight())
		}
	}
	terminalBalanced(t, g)
	m := metricsText(t, g)
	if counter(m, `flowshield_config_reloads_total{result="applied",source="control_plane"}`) != 61 {
		t.Fatalf("reload count:\n%s", grep(m, "config_reloads"))
	}
}

// In-flight requests keep their permit on the *same* limiter across a
// reload, so capacity is never doubled; a changed limit applies to new
// requests immediately.
func TestReloadKeepsInFlightAccountingAndAppliesNewLimit(t *testing.T) {
	up := newPathUpstream(t)
	g := startGW(t, up.URL, nil)
	rc := remoteA(up.URL)
	rc.Upstreams[0].Concurrency = fixedCC(2)
	reload(t, g, rc, "a")
	before := g.snap().upstreams[0].Limiter

	out := make(chan int, 4)
	asyncGet(t, g.url+"/block/1", out)
	asyncGet(t, g.url+"/block/2", out)
	waitFor(t, func() bool { return up.total.Load() == 2 })

	rc = remoteA(up.URL)
	rc.Upstreams[0].Concurrency = fixedCC(3)
	reload(t, g, rc, "b")
	after := g.snap().upstreams[0].Limiter
	if before != after || after.InFlight() != 2 || after.Limit() != 3 {
		t.Fatalf("limiter not carried over: same=%v inflight=%d limit=%d", before == after, after.InFlight(), after.Limit())
	}
	// One slot left under the new limit of 3, then full.
	asyncGet(t, g.url+"/block/3", out)
	waitFor(t, func() bool { return up.total.Load() == 3 })
	if code, reason := status(t, g.url+"/api/x"); code != 503 || reason != string(ReasonConcurrencyLimit) {
		t.Fatalf("limit after reload must count pre-reload requests: %d %s", code, reason)
	}
	close(up.release)
	for i := 0; i < 3; i++ {
		if c := <-out; c != 200 {
			t.Fatalf("in-flight request across reload failed: %d", c)
		}
	}
	waitFor(t, func() bool { return after.InFlight() == 0 })
	terminalBalanced(t, g)
}

// Adaptive state survives a reload that does not change the scope's
// settings, and is clamped (event "reconfigured") when the bounds change.
func TestReloadCarriesAdaptiveStateAndClamps(t *testing.T) {
	up := newPathUpstream(t)
	g := startGW(t, up.URL, nil)
	cc := &config.ConcurrencyConfig{Algorithm: config.AlgorithmAIMD, InitialLimit: 40, MinLimit: 2, MaxLimit: 100}
	rc := remoteA(up.URL)
	rc.Upstreams[0].Concurrency = cc
	reload(t, g, rc, "a")
	ctl := g.snap().upstreams[0].Controller
	if ctl.Snapshot().Limit != 40 {
		t.Fatalf("initial limit %d", ctl.Snapshot().Limit)
	}
	reload(t, g, rc, "a2") // same settings: same controller, untouched
	if g.snap().upstreams[0].Controller != ctl || len(ctl.Events()) != 1 {
		t.Fatalf("unchanged scope must keep its controller (events %d)", len(ctl.Events()))
	}
	lower := *cc
	lower.MaxLimit, lower.InitialLimit = 10, 5
	rc2 := remoteA(up.URL)
	rc2.Upstreams[0].Concurrency = &lower
	reload(t, g, rc2, "b")
	s := g.snap().upstreams[0].Controller.Snapshot()
	if g.snap().upstreams[0].Controller != ctl || s.Limit != 10 || s.EnforcedLimit != 10 ||
		s.LastAdjustment == nil || s.LastAdjustment.Reason != control.ReasonReconfigured {
		t.Fatalf("clamp on reload: limit=%d enforced=%d last=%+v", s.Limit, s.EnforcedLimit, s.LastAdjustment)
	}
}

// A queued request whose workload is removed by a reload is still served
// (its queue is retired, not dropped).
func TestReloadRetiredQueueStillServesWaiters(t *testing.T) {
	up := newPathUpstream(t)
	g := startGW(t, up.URL, nil)
	rc := remoteB(up.URL)
	rc.Upstreams[0].Concurrency = fixedCC(1)
	reload(t, g, rc, "b")

	out := make(chan int, 2)
	asyncGet(t, g.url+"/other/block", out)
	waitFor(t, func() bool { return up.total.Load() == 1 })
	asyncGet(t, g.url+"/other/queued", out)
	waitFor(t, func() bool { return g.sched.Waiting() == 1 })

	a := remoteA(up.URL)
	a.Upstreams[0].Concurrency = fixedCC(1)
	reload(t, g, a, "a") // workload "batch" disappears
	var retired bool
	for _, s := range g.sched.Stats() {
		retired = retired || (s.Name == "batch" && s.Retired && s.Length == 1)
	}
	if !retired {
		t.Fatalf("queue of the removed workload must be retired with its waiter: %+v", g.sched.Stats())
	}
	close(up.release)
	if x, y := <-out, <-out; x != 200 || y != 200 {
		t.Fatalf("waiter of a removed workload must be served: %d %d", x, y)
	}
	waitFor(t, func() bool {
		for _, s := range g.sched.Stats() {
			if s.Name == "batch" {
				return false
			}
		}
		return true
	})
	terminalBalanced(t, g)
}

// Breaker state survives a reload with unchanged settings; new settings give a new breaker.
func TestReloadBreakerState(t *testing.T) {
	up := newPathUpstream(t)
	g := startGW(t, up.URL, func(c *config.Config) { c.Admin.Token = adminToken })
	reload(t, g, remoteA(up.URL), "a")
	g.snap().upstreams[0].Breaker.ForceOpen()
	reload(t, g, remoteB(up.URL), "b") // same breaker settings
	if code, reason := status(t, g.url+"/api/x"); code != 503 || reason != string(ReasonCircuitOpen) {
		t.Fatalf("open circuit must survive an unrelated reload: %d %s", code, reason)
	}
	rc := remoteA(up.URL)
	rc.Upstreams[0].CircuitBreaker = &config.CircuitBreakerConfig{MinRequests: 50}
	reload(t, g, rc, "c")
	if code, _ := status(t, g.url+"/api/x"); code != 200 {
		t.Fatalf("changed breaker settings start a new (closed) breaker: %d", code)
	}
}

// Cold start with only a control plane configured: fail closed until a
// configuration arrives, then serve.
func TestColdStartWithoutConfigurationFailsClosed(t *testing.T) {
	up := newPathUpstream(t)
	cfg, err := config.Load([]string{"FLOWSHIELD_LISTEN=127.0.0.1:0", "FLOWSHIELD_ADMIN_LISTEN=127.0.0.1:0",
		"FLOWSHIELD_MODE=development", "FLOWSHIELD_CONTROL_PLANE_URL=http://127.0.0.1:1",
		"FLOWSHIELD_CONTROL_PLANE_TOKEN=0123456789abcdef0123"})
	if err != nil {
		t.Fatal(err)
	}
	gw, err := New(cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)), "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := gw.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = gw.Shutdown(ctx)
	})
	g := &testGW{Gateway: gw, url: "http://" + gw.ProxyAddr(), adminURL: "http://" + gw.AdminAddr()}
	if code, reason := status(t, g.url+"/x"); code != 503 || reason != string(ReasonNotConfigured) {
		t.Fatalf("unconfigured gateway must fail closed: %d %s", code, reason)
	}
	if r, _ := get(t, g.adminURL+"/readyz"); r.StatusCode != 503 {
		t.Fatalf("readyz must fail while unconfigured: %d", r.StatusCode)
	}
	if r, _ := get(t, g.adminURL+"/livez"); r.StatusCode != 200 {
		t.Fatalf("livez must pass: %d", r.StatusCode)
	}
	reload(t, g, remoteA(up.URL), "a")
	if code, _ := status(t, g.url+"/api/x"); code != 200 {
		t.Fatalf("configured gateway must serve: %d", code)
	}
	if r, _ := get(t, g.adminURL+"/readyz"); r.StatusCode != 200 {
		t.Fatalf("readyz after configuration: %d", r.StatusCode)
	}
	terminalBalanced(t, g)
}

// Multi-application isolation: with unmatched_route "reject", a request for
// an unknown host is refused, never sent to an arbitrary upstream.
func TestUnmatchedRouteReject(t *testing.T) {
	up := newPathUpstream(t)
	g := startGW(t, up.URL, nil)
	rc := &config.RemoteConfig{
		Upstreams: []config.UpstreamConfig{{Name: "shop.api", URL: up.URL}},
		Routes: []config.RouteConfig{{Name: "shop.default", PathPrefix: "/", Hosts: []string{"shop.example"},
			Upstream: "shop.api"}},
		UnmatchedRoute: config.UnmatchedReject,
	}
	reload(t, g, rc, "r")
	req, _ := http.NewRequest(http.MethodGet, g.url+"/x", nil)
	req.Host = "shop.example"
	if r, _ := do(t, req); r.StatusCode != 200 {
		t.Fatalf("matched host: %d", r.StatusCode)
	}
	req, _ = http.NewRequest(http.MethodGet, g.url+"/x", nil)
	req.Host = "other.example"
	r, _ := do(t, req)
	if r.StatusCode != 404 || r.Header.Get(HeaderRejectReason) != string(ReasonNoRoute) {
		t.Fatalf("unknown host must get 404 no_route: %d %s", r.StatusCode, r.Header.Get(HeaderRejectReason))
	}
	if up.hits.Load() != 1 {
		t.Fatalf("unmatched request reached the upstream (%d hits)", up.hits.Load())
	}
	terminalBalanced(t, g)
}

// The dial-time guard blocks link-local destinations that a host *name*
// could resolve to (cloud metadata), whatever the configuration source.
func TestDialGuardBlocksLinkLocalAddresses(t *testing.T) {
	g := &Gateway{cfg: &config.Config{}}
	guard := g.dialGuard()
	for _, a := range []string{"169.254.169.254:80", "[fe80::1]:443", "[::ffff:169.254.1.1]:80"} {
		if err := guard("tcp", a, nil); err == nil {
			t.Errorf("%s must be blocked", a)
		}
	}
	for _, a := range []string{"10.0.0.5:8000", "127.0.0.1:80", "[2001:db8::1]:443"} {
		if err := guard("tcp", a, nil); err != nil {
			t.Errorf("%s must be allowed: %v", a, err)
		}
	}
	g.cfg.Security.AllowLinkLocalUpstreams = true
	if g.dialGuard() != nil {
		t.Error("explicit opt-in disables the guard")
	}
}

// /config reports the active source and revision.
func TestAdminConfigEndpoint(t *testing.T) {
	up := newPathUpstream(t)
	g := startGW(t, up.URL, func(c *config.Config) { c.Admin.Token = adminToken })
	if _, body := adminDo(t, g, http.MethodGet, "/config"); !strings.Contains(body, `"source":"local"`) {
		t.Fatalf("local source expected: %s", body)
	}
	reload(t, g, remoteA(up.URL), "rev-1")
	_, body := adminDo(t, g, http.MethodGet, "/config")
	if !strings.Contains(body, `"source":"control_plane"`) || !strings.Contains(body, `"revision":"rev-1"`) {
		t.Fatalf("/config after reload: %s", body)
	}
}
