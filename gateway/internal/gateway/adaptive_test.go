package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"flowshield/gateway/internal/config"
	"flowshield/gateway/internal/control"
)

func fastWindows(c *config.ConcurrencyConfig) {
	c.MinSamples, c.MinDuration, c.MaxDuration, c.Cooldown = 5, 20*time.Millisecond, 200*time.Millisecond, 50*time.Millisecond
	c.StaleAfter, c.IdleResetAfter = time.Second, 0
}

func controllerSnapshot(t *testing.T, g *testGW) control.Snapshot {
	t.Helper()
	_, body := get(t, g.adminURL+"/controllers")
	var out []control.Snapshot
	if err := json.Unmarshal([]byte(body), &out); err != nil || len(out) == 0 {
		t.Fatalf("bad /controllers response %q: %v", body, err)
	}
	return out[0]
}

// Gateway-generated rejections are demand evidence, never failure signals:
// they must not reduce the limit; with healthy completions they justify an increase.
func TestRejectionsAreNotUpstreamFailures(t *testing.T) {
	up := newBlockingUpstream(t)
	g := startGW(t, up.URL, func(c *config.Config) {
		cc := &config.ConcurrencyConfig{Algorithm: config.AlgorithmAIMD, InitialLimit: 2, MinLimit: 1, MaxLimit: 50}
		fastWindows(cc)
		c.Limits.Concurrency = cc
	})
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); get(t, g.url+"/") }()
	}
	waitFor(t, func() bool { return up.cur.Load() == 2 })
	for i := 0; i < 30; i++ {
		if r, _ := get(t, g.url+"/"); r.StatusCode != 503 {
			t.Fatalf("expected rejection, got %d", r.StatusCode)
		}
	}
	time.Sleep(300 * time.Millisecond) // windows expire via the ticker
	if l := g.snap().upstreams[0].Limiter.Limit(); l != 2 {
		t.Fatalf("rejections must not change the limit: %d", l)
	}
	close(up.release)
	wg.Wait()
	// Healthy completions at the limit (plus the earlier rejections) are evidence for an increase.
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 64}}
	deadline := time.Now().Add(5 * time.Second)
	for g.snap().upstreams[0].Limiter.Limit() <= 2 && time.Now().Before(deadline) {
		var wg2 sync.WaitGroup
		for i := 0; i < 4; i++ {
			wg2.Add(1)
			go func() {
				defer wg2.Done()
				if r, err := client.Get(g.url + "/"); err == nil {
					io.Copy(io.Discard, r.Body)
					r.Body.Close()
				}
			}()
		}
		wg2.Wait()
	}
	s := controllerSnapshot(t, g)
	if s.Limit <= 2 || s.LastAdjustment == nil || s.LastAdjustment.Reason != control.ReasonHeadroomIncrease {
		t.Fatalf("expected a headroom increase, got limit %d last %+v", s.Limit, s.LastAdjustment)
	}
	if strings.Contains(metricsText(t, g), `reason="error_rate_exceeded"`) {
		t.Fatal("rejections were treated as failures")
	}
}

func TestUpstreamFailuresReduceAdaptiveLimit(t *testing.T) {
	var fail atomic.Bool
	fail.Store(true)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			w.WriteHeader(503)
		}
	}))
	defer up.Close()
	g := startGW(t, up.URL, func(c *config.Config) {
		cc := &config.ConcurrencyConfig{Algorithm: config.AlgorithmGradient, InitialLimit: 20, MinLimit: 2, MaxLimit: 50}
		fastWindows(cc)
		c.Limits.Concurrency = cc
	})
	deadline := time.Now().Add(5 * time.Second)
	for g.snap().upstreams[0].Limiter.Limit() >= 20 && time.Now().Before(deadline) {
		get(t, g.url+"/")
	}
	s := controllerSnapshot(t, g)
	if s.Limit >= 20 || s.LastAdjustment.Reason != control.ReasonErrorRate {
		t.Fatalf("upstream 503s must reduce the limit with reason error_rate_exceeded: %+v", s.LastAdjustment)
	}
	m := metricsText(t, g)
	for _, want := range []string{
		`flowshield_limit_changes_total{direction="decrease",reason="error_rate_exceeded",scope="upstream:default"}`,
		`flowshield_concurrency_limit{algorithm="gradient",mode="protect",scope="upstream:default"}`,
		`flowshield_controller_state{scope="upstream:default",state="decreasing"} 1`,
		`flowshield_capacity_confidence{scope="upstream:default"}`,
		`flowshield_controller_sample_age_seconds{scope="upstream:default"}`,
	} {
		if !strings.Contains(m, want) {
			t.Errorf("missing metric %s", want)
		}
	}
	if !strings.Contains(g.logs.String(), `"msg":"concurrency limit changed"`) {
		t.Error("limit changes must be logged with their reason")
	}
}

func TestObserveModeEnforcesOnlySafetyLimit(t *testing.T) {
	up := echoUpstream(t)
	g := startGW(t, up.URL, func(c *config.Config) {
		cc := &config.ConcurrencyConfig{Algorithm: config.AlgorithmGradient, Mode: config.ModeObserve, InitialLimit: 3, MinLimit: 1, MaxLimit: 40}
		fastWindows(cc)
		c.Limits.Concurrency = cc
	})
	if l := g.snap().upstreams[0].Limiter.Limit(); l != 40 {
		t.Fatalf("observe mode must enforce max_limit (40), got %d", l)
	}
	s := controllerSnapshot(t, g)
	if s.Mode != config.ModeObserve || s.EnforcedLimit != 40 || s.Limit != 3 {
		t.Fatalf("snapshot: %+v", s)
	}
}

func TestStatusShowsControllers(t *testing.T) {
	up := echoUpstream(t)
	g := startGW(t, up.URL, func(c *config.Config) {
		c.Limits.Concurrency = &config.ConcurrencyConfig{Algorithm: config.AlgorithmAIMD}
		c.Routes = []config.RouteConfig{{Name: "w", PathPrefix: "/w", Concurrency: &config.ConcurrencyConfig{Algorithm: config.AlgorithmGradient, MaxLimit: 10}}}
	})
	_, body := get(t, g.adminURL+"/status")
	for _, want := range []string{`"controllers"`, `"scope":"upstream:default"`, `"scope":"route:w"`, `"estimate"`,
		`"confidence"`, `"last_adjustment"`, `"reason":"initial"`} {
		if !strings.Contains(body, want) {
			t.Errorf("status missing %s", want)
		}
	}
	// Route scopes are fed too.
	for i := 0; i < 3; i++ {
		get(t, g.url+"/w/x")
	}
	var route control.Snapshot
	_, b := get(t, g.adminURL+"/controllers")
	var all []control.Snapshot
	_ = json.Unmarshal([]byte(b), &all)
	for _, s := range all {
		if s.Scope == "route:w" {
			route = s
		}
	}
	if route.Scope == "" || route.Config.MaxLimit != 10 {
		t.Fatalf("route controller missing: %+v", all)
	}
}
