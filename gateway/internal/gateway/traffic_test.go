package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"flowshield/gateway/internal/config"
)

// ---- Phase 4 helpers ---------------------------------------------------------------

const adminToken = "0123456789abcdef0123456789"

func adminDo(t *testing.T, g *testGW, method, path string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest(method, g.adminURL+path, nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	return do(t, req)
}

// pathUpstream blocks requests whose path contains "/block" until released
// and answers the rest immediately; it records peak concurrency per prefix.
type pathUpstream struct {
	*httptest.Server
	release chan struct{}
	mu      sync.Mutex
	cur     map[string]int
	peak    map[string]int
	total   atomic.Int64
	hits    atomic.Int64
}

func newPathUpstream(t *testing.T) *pathUpstream {
	u := &pathUpstream{release: make(chan struct{}), cur: map[string]int{}, peak: map[string]int{}}
	u.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.hits.Add(1)
		key := "all"
		u.mu.Lock()
		u.cur[key]++
		if u.cur[key] > u.peak[key] {
			u.peak[key] = u.cur[key]
		}
		u.mu.Unlock()
		u.total.Add(1)
		defer func() {
			u.mu.Lock()
			u.cur[key]--
			u.mu.Unlock()
			u.total.Add(-1)
		}()
		if strings.Contains(r.URL.Path, "/block") {
			select {
			case <-u.release:
			case <-r.Context().Done():
				return
			}
		}
		fmt.Fprint(w, "ok:"+r.URL.Path)
	}))
	t.Cleanup(u.Server.Close)
	return u
}

func (u *pathUpstream) peakAll() int { u.mu.Lock(); defer u.mu.Unlock(); return u.peak["all"] }

func status(t *testing.T, url string) (int, string) {
	t.Helper()
	r, _ := get(t, url)
	return r.StatusCode, r.Header.Get(HeaderRejectReason)
}

func asyncGet(t *testing.T, url string, out chan<- int) {
	go func() {
		r, err := http.Get(url)
		if err != nil {
			out <- -1
			return
		}
		io.Copy(io.Discard, r.Body)
		r.Body.Close()
		out <- r.StatusCode
	}()
}

// terminalBalanced checks the lifecycle invariant: every incoming request
// reached exactly one terminal state and no illegal transition happened.
func terminalBalanced(t *testing.T, g *testGW) {
	t.Helper()
	waitFor(t, func() bool {
		m := metricsText(t, g)
		return sumSeries(m, "flowshield_requests_incoming_total") == sumSeries(m, "flowshield_requests_terminal_total")
	})
	m := metricsText(t, g)
	if strings.Contains(m, "flowshield_lifecycle_violations_total{") {
		t.Fatalf("lifecycle violations:\n%s", grep(m, "lifecycle_violations"))
	}
}

func sumSeries(m, name string) float64 {
	var s float64
	for _, l := range strings.Split(m, "\n") {
		if strings.HasPrefix(l, name+"{") {
			var f float64
			fmt.Sscan(l[strings.LastIndexByte(l, ' ')+1:], &f)
			s += f
		}
	}
	return s
}

// ---- 1. classification -------------------------------------------------------------

func TestClassificationTemplatesHostsHeadersAndDefault(t *testing.T) {
	up := echoUpstream(t)
	g := startGW(t, up.URL, func(c *config.Config) {
		c.Security.TrustedProxies = []string{"127.0.0.1"}
		c.Workloads = []config.WorkloadConfig{{Name: "detail"}, {Name: "partner"}, {Name: "shop"}, {Name: "catch"}}
		c.Routes = []config.RouteConfig{
			{Name: "prefix", PathPrefix: "/api/"},
			{Name: "event", Path: "/api/events/{id}", Methods: []string{"GET"}, Workload: "detail"},
			{Name: "event-partner", Path: "/api/events/{id}", Headers: map[string]string{"X-Tier": "partner"}, Workload: "partner"},
			{Name: "shop", PathPrefix: "/api/", Hosts: []string{"shop.example.com"}, Workload: "shop"},
			{Name: "files", Path: "/files/{*}", Workload: "catch"},
		}
	})
	cases := []struct {
		method, path, host string
		hdr                map[string]string
		want               string
	}{
		{"GET", "/api/events/42", "", nil, "event"},
		{"GET", "/api/events/42/", "", nil, "event"},       // trailing slash ignored
		{"GET", "/api/events/42/seats", "", nil, "prefix"}, // template is exact
		{"POST", "/api/events/42", "", nil, "prefix"},      // method filter
		{"GET", "/api/events/42", "", map[string]string{"X-Tier": "partner"}, "event-partner"},
		{"GET", "/api/x", "SHOP.example.com:8080", nil, "shop"},    // host, case and port
		{"GET", "/api/events/42", "shop.example.com", nil, "shop"}, // virtual host beats a longer host-less path
		{"GET", "/files", "", nil, "files"},                        // catch-all: zero segments
		{"GET", "/files/a/b/c", "", nil, "files"},
		{"GET", "/elsewhere", "", nil, "default"},
		{"GET", "/x/../api/events/7", "", nil, "event"}, // cleaned path
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, c.path, nil)
		req.RemoteAddr = "127.0.0.1:1234"
		if c.host != "" {
			req.Host = c.host
		}
		for k, v := range c.hdr {
			req.Header.Set(k, v)
		}
		if got := g.snap().classifier.classify(req).Name; got != c.want {
			t.Errorf("%s %s host=%q %v: got route %q, want %q", c.method, c.path, c.host, c.hdr, got, c.want)
		}
	}
	// Header conditions are believed only from trusted proxies (default
	// header_source): an untrusted client cannot pick a workload by header.
	req := httptest.NewRequest("GET", "/api/events/42", nil)
	req.RemoteAddr = "203.0.113.9:5555"
	req.Header.Set("X-Tier", "partner")
	if got := g.snap().classifier.classify(req).Name; got != "event" {
		t.Fatalf("spoofed header from an untrusted peer selected %q", got)
	}
	// Unbounded paths never become metric labels: only route names do.
	for i := 0; i < 200; i++ {
		get(t, fmt.Sprintf("%s/api/events/%d", g.url, i))
		get(t, fmt.Sprintf("%s/random/%d", g.url, i))
	}
	m := metricsText(t, g)
	if strings.Contains(m, "/random/") || strings.Contains(m, "/api/events/1") {
		t.Fatal("request paths leaked into metric labels")
	}
	if n := strings.Count(m, "flowshield_requests_incoming_total{"); n > 6 {
		t.Fatalf("incoming series must be bounded by routes, got %d", n)
	}
}

// ---- 2. hierarchical budgets --------------------------------------------------------

func TestSharedBudgetEnforcedAcrossRoutesAndWorkloads(t *testing.T) {
	up := newPathUpstream(t)
	g := startGW(t, up.URL, func(c *config.Config) {
		c.Budgets = []config.BudgetConfig{{Name: "database", MaxConcurrency: 4}}
		c.Workloads = []config.WorkloadConfig{
			{Name: "reads", Budgets: []config.BudgetRef{{Name: "database", Cost: 1}}},
			{Name: "writes", Budgets: []config.BudgetRef{{Name: "database", Cost: 2}}},
		}
		// Each route alone would allow far more; the shared budget is the binding scope.
		c.Routes = []config.RouteConfig{
			{Name: "read", PathPrefix: "/read/", Workload: "reads", MaxConcurrency: 10},
			{Name: "write", PathPrefix: "/write/", Workload: "writes", MaxConcurrency: 10},
		}
	})
	out := make(chan int, 20)
	asyncGet(t, g.url+"/write/block", out) // 2 units
	asyncGet(t, g.url+"/read/block", out)  // 1 unit
	asyncGet(t, g.url+"/read/block", out)  // 1 unit → budget full (4/4)
	waitFor(t, func() bool { return g.snap().budgets[0].Limiter.InFlight() == 4 })
	if code, reason := status(t, g.url+"/read/x"); code != 503 || reason != "concurrency_limit" {
		t.Fatalf("budget must reject reads: %d %s", code, reason)
	}
	if code, _ := status(t, g.url+"/write/x"); code != 503 {
		t.Fatalf("budget must reject writes: %d", code)
	}
	if code, _ := status(t, g.url+"/other"); code != 200 {
		t.Fatalf("traffic outside the budget is unaffected: %d", code)
	}
	if g.snap().routes[0].Limiter.InFlight()+g.snap().routes[1].Limiter.InFlight() != 3 {
		t.Fatal("rejected requests must roll back route permits")
	}
	close(up.release)
	for i := 0; i < 3; i++ {
		if c := <-out; c != 200 {
			t.Fatalf("held request: %d", c)
		}
	}
	waitFor(t, func() bool {
		return g.snap().budgets[0].Limiter.InFlight() == 0 && g.snap().upstreams[0].Limiter.InFlight() == 0
	})
	terminalBalanced(t, g)
}

func TestWorkloadConcurrencyBudget(t *testing.T) {
	up := newPathUpstream(t)
	g := startGW(t, up.URL, func(c *config.Config) {
		c.Workloads = []config.WorkloadConfig{{Name: "bulk", MaxConcurrency: 2}}
		c.Routes = []config.RouteConfig{{Name: "a", PathPrefix: "/a/", Workload: "bulk"}, {Name: "b", PathPrefix: "/b/", Workload: "bulk"}}
	})
	out := make(chan int, 4)
	asyncGet(t, g.url+"/a/block", out)
	asyncGet(t, g.url+"/b/block", out)
	waitFor(t, func() bool { return up.total.Load() == 2 })
	if code, _ := status(t, g.url+"/a/x"); code != 503 {
		t.Fatal("workload budget spans both routes")
	}
	close(up.release)
	<-out
	<-out
}

// ---- 3. queues ---------------------------------------------------------------------

func queueCfg(c *config.Config, maxLen int, wait time.Duration) {
	c.Upstreams[0].MaxConcurrency = 1
	c.Workloads = []config.WorkloadConfig{{Name: "default", ProtectionPolicy: config.ProtectionPolicy{
		Admission: config.AdmissionQueue, Queue: &config.QueueConfig{MaxLength: maxLen, MaxWait: wait}}}}
}

func TestQueueAdmitsWaiterWhenCapacityFrees(t *testing.T) {
	up := newPathUpstream(t)
	g := startGW(t, up.URL, func(c *config.Config) { queueCfg(c, 5, 5*time.Second) })
	out := make(chan int, 3)
	asyncGet(t, g.url+"/block", out)
	waitFor(t, func() bool { return up.total.Load() == 1 })
	asyncGet(t, g.url+"/x", out)
	waitFor(t, func() bool { return g.sched.Waiting() == 1 })
	if up.hits.Load() != 1 {
		t.Fatal("a queued request must not reach the upstream")
	}
	close(up.release)
	if a, b := <-out, <-out; a != 200 || b != 200 {
		t.Fatalf("queued request must be served, got %d %d", a, b)
	}
	m := metricsText(t, g)
	if counter(m, `flowshield_queue_events_total{event="granted",workload="default"}`) != 1 {
		t.Fatalf("queue grant not counted:\n%s", grep(m, "queue_events"))
	}
	terminalBalanced(t, g)
}

func TestQueueOverflowTimeoutAndCancellation(t *testing.T) {
	up := newPathUpstream(t)
	defer close(up.release)
	g := startGW(t, up.URL, func(c *config.Config) { queueCfg(c, 2, 150*time.Millisecond) })
	out := make(chan int, 10)
	asyncGet(t, g.url+"/block", out)
	waitFor(t, func() bool { return up.total.Load() == 1 })

	// Cancellation while queued: removed, never forwarded, nothing leaked.
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", g.url+"/cancelled", nil)
	go http.DefaultClient.Do(req)
	waitFor(t, func() bool { return g.sched.Waiting() == 1 })
	cancel()
	waitFor(t, func() bool { return g.sched.Waiting() == 0 })

	// Fill the queue (2), the third overflows immediately.
	asyncGet(t, g.url+"/q1", out)
	asyncGet(t, g.url+"/q2", out)
	waitFor(t, func() bool { return g.sched.Waiting() == 2 })
	start := time.Now()
	if code, reason := status(t, g.url+"/q3"); code != 503 || reason != "queue_full" {
		t.Fatalf("want 503 queue_full, got %d %s", code, reason)
	}
	if time.Since(start) > 100*time.Millisecond {
		t.Fatal("overflow must be rejected immediately")
	}
	// The two waiters time out after max_wait.
	for i := 0; i < 2; i++ {
		if c := <-out; c != 503 {
			t.Fatalf("waiter: want 503 queue_timeout, got %d", c)
		}
	}
	if up.hits.Load() != 1 {
		t.Fatalf("only the first request may reach the upstream, got %d", up.hits.Load())
	}
	m := metricsText(t, g)
	for _, want := range []string{
		`flowshield_rejections_total{reason="queue_full",route="default"} 1`,
		`flowshield_rejections_total{reason="queue_timeout",route="default"} 2`,
		`flowshield_queue_events_total{event="cancelled",workload="default"} 1`,
		`flowshield_requests_terminal_total{route="default",state="cancelled",workload="default"} 1`,
		`flowshield_requests_terminal_total{route="default",state="timed_out",workload="default"} 2`,
	} {
		if !strings.Contains(m, want) {
			t.Errorf("missing %s", want)
		}
	}
	if g.snap().upstreams[0].Limiter.InFlight() != 1 {
		t.Fatal("only the blocked request holds a permit")
	}
}

func TestWorkloadDeadlineAppliesToQueueAndUpstream(t *testing.T) {
	up := newPathUpstream(t)
	defer close(up.release)
	g := startGW(t, up.URL, func(c *config.Config) {
		queueCfg(c, 5, 5*time.Second)
		c.Workloads[0].Deadline = 150 * time.Millisecond
		// "holder" has no deadline: it occupies the only slot while a default request waits.
		c.Workloads = append(c.Workloads, config.WorkloadConfig{Name: "holder"})
		c.Routes = []config.RouteConfig{{Name: "hold", PathPrefix: "/hold/", Workload: "holder"}}
	})
	// Upstream part: the deadline bounds the proxied request (504).
	start := time.Now()
	resp, _ := get(t, g.url+"/block")
	if resp.StatusCode != 504 || time.Since(start) > 2*time.Second {
		t.Fatalf("deadline must time out the upstream call: %d", resp.StatusCode)
	}
	// Queue part: the deadline is shorter than max_wait.
	out := make(chan int, 1)
	asyncGet(t, g.url+"/hold/block", out) // holds the only slot until released
	waitFor(t, func() bool { return up.total.Load() == 1 })
	code, reason := status(t, g.url+"/x")
	if code != 503 || reason != "deadline_exceeded" {
		t.Fatalf("want deadline_exceeded while queued, got %d %s", code, reason)
	}
	up.release <- struct{}{}
	<-out
	terminalBalanced(t, g)
}

func TestPriorityAndNoWaitWorkloads(t *testing.T) {
	up := newPathUpstream(t)
	g := startGW(t, up.URL, func(c *config.Config) {
		c.Upstreams[0].MaxConcurrency = 1
		q := &config.QueueConfig{MaxLength: 10, MaxWait: 5 * time.Second}
		c.Policies = []config.PolicyConfig{{Name: "waits", ProtectionPolicy: config.ProtectionPolicy{Admission: config.AdmissionQueue, Queue: q}}}
		c.Limits.Queue.AgingInterval = time.Minute // no aging in this test
		c.Workloads = []config.WorkloadConfig{
			{Name: "high", Policy: "waits", ProtectionPolicy: config.ProtectionPolicy{Priority: config.PriorityHigh}},
			{Name: "low", Policy: "waits", ProtectionPolicy: config.ProtectionPolicy{Priority: config.PriorityLow}},
			{Name: "nowait", ProtectionPolicy: config.ProtectionPolicy{Admission: config.AdmissionReject}},
		}
		c.Routes = []config.RouteConfig{{Name: "h", PathPrefix: "/h/", Workload: "high"},
			{Name: "l", PathPrefix: "/l/", Workload: "low"}, {Name: "n", PathPrefix: "/n/", Workload: "nowait"}}
	})
	out := make(chan int, 4)
	asyncGet(t, g.url+"/l/block", out)
	waitFor(t, func() bool { return up.total.Load() == 1 })
	low := make(chan int, 1)
	asyncGet(t, g.url+"/l/x", low)
	waitFor(t, func() bool { return g.sched.Waiting() == 1 })
	high := make(chan int, 1)
	asyncGet(t, g.url+"/h/block", high) // arrives later, higher priority
	waitFor(t, func() bool { return g.sched.Waiting() == 2 })
	if code, reason := status(t, g.url+"/n/x"); code != 503 || reason != "concurrency_limit" {
		t.Fatalf("a workload that cannot wait is rejected at once: %d %s", code, reason)
	}
	up.release <- struct{}{} // finish the first request: the slot goes to "high"
	waitFor(t, func() bool { return up.hits.Load() == 2 })
	if g.sched.Waiting() != 1 {
		t.Fatal("low must still wait")
	}
	close(up.release)
	if <-out != 200 || <-high != 200 || <-low != 200 {
		t.Fatal("all queued requests must complete")
	}
}

// ---- 4. rate limits ---------------------------------------------------------------

func TestClientRateLimitAndTrustedIdentity(t *testing.T) {
	up := echoUpstream(t)
	g := startGW(t, up.URL, func(c *config.Config) {
		c.Workloads = []config.WorkloadConfig{{Name: "default", ProtectionPolicy: config.ProtectionPolicy{
			ClientRateLimit: &config.RateLimitConfig{RPS: 0.01, Burst: 2}}}}
		c.Limits.ClientIdentity = "header:X-Client-Id"
	})
	send := func(id string) int {
		req, _ := http.NewRequest("GET", g.url+"/", nil)
		req.Header.Set("X-Client-Id", id)
		r, _ := do(t, req)
		return r.StatusCode
	}
	// The peer (127.0.0.1) is not a trusted proxy: the header is ignored and
	// all requests share the IP identity, whatever header they send.
	if a, b, c := send("a"), send("b"), send("c"); a != 200 || b != 200 || c != 429 {
		t.Fatalf("spoofable header must not create new identities: %d %d %d", a, b, c)
	}
	r, _ := get(t, g.url+"/")
	if r.Header.Get(HeaderRejectReason) != "client_rate_limited" || r.Header.Get("Retry-After") == "" {
		t.Fatalf("want client_rate_limited with Retry-After: %v", r.Header)
	}

	g2 := startGW(t, up.URL, func(c *config.Config) {
		c.Workloads = []config.WorkloadConfig{{Name: "default", ProtectionPolicy: config.ProtectionPolicy{
			ClientRateLimit: &config.RateLimitConfig{RPS: 0.01, Burst: 1}}}}
		c.Limits.ClientIdentity = "header:X-Client-Id"
		c.Security.TrustedProxies = []string{"127.0.0.1"}
	})
	send2 := func(id string) int {
		req, _ := http.NewRequest("GET", g2.url+"/", nil)
		req.Header.Set("X-Client-Id", id)
		r, _ := do(t, req)
		return r.StatusCode
	}
	// From a trusted proxy the header identifies clients independently.
	if a1, b1, a2 := send2("a"), send2("b"), send2("a"); a1 != 200 || b1 != 200 || a2 != 429 {
		t.Fatalf("trusted identity header: %d %d %d", a1, b1, a2)
	}
}

func TestLayeredRateLimitsRefundTokens(t *testing.T) {
	up := echoUpstream(t)
	g := startGW(t, up.URL, func(c *config.Config) {
		c.Limits.RateLimit = config.RateLimitConfig{RPS: 0.001, Burst: 3}        // global
		c.Upstreams[0].RateLimit = &config.RateLimitConfig{RPS: 0.001, Burst: 3} // application
		c.Workloads = []config.WorkloadConfig{{Name: "tiny", ProtectionPolicy: config.ProtectionPolicy{
			RateLimit: &config.RateLimitConfig{RPS: 0.001, Burst: 1}}}}
		c.Routes = []config.RouteConfig{{Name: "t", PathPrefix: "/t/", Workload: "tiny"}}
	})
	codes := []int{}
	for i := 0; i < 4; i++ {
		c, _ := status(t, g.url+"/t/x")
		codes = append(codes, c)
	}
	if fmt.Sprint(codes) != "[200 429 429 429]" {
		t.Fatalf("workload limit: %v", codes)
	}
	// The workload's rejections refunded the global and application tokens,
	// so other traffic still has 2 of 3.
	if a, _ := status(t, g.url+"/other"); a != 200 {
		t.Fatal("refund failed")
	}
	if b, _ := status(t, g.url+"/other"); b != 200 {
		t.Fatal("refund failed")
	}
	if c, _ := status(t, g.url+"/other"); c != 429 {
		t.Fatal("global burst exhausted after 3 admitted requests")
	}
}

// ---- 5. circuit breakers -----------------------------------------------------------

func TestCircuitOpensFastFailsAndRecovers(t *testing.T) {
	var failing atomic.Bool
	failing.Store(true)
	var hits atomic.Int64
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if failing.Load() {
			w.WriteHeader(503)
			return
		}
		w.Write([]byte("ok"))
	}))
	defer up.Close()
	g := startGW(t, up.URL, func(c *config.Config) {
		c.Admin.Token = adminToken
		c.Upstreams[0].CircuitBreaker = &config.CircuitBreakerConfig{MinRequests: 5, FailureRatio: 0.5,
			OpenDuration: 200 * time.Millisecond, HalfOpenRequests: 2}
	})
	for i := 0; i < 5; i++ {
		if c, _ := status(t, g.url+"/"); c != 503 {
			t.Fatal("upstream 503 passes through while closed")
		}
	}
	code, reason := status(t, g.url+"/")
	if code != 503 || reason != "circuit_open" {
		t.Fatalf("circuit must be open: %d %q", code, reason)
	}
	if hits.Load() != 5 {
		t.Fatal("an open circuit must not reach the upstream")
	}
	// Gateway-side rejections are not upstream failures and the limit counters show the difference.
	failing.Store(false)
	// Half-open: two successful trials close the circuit.
	waitFor(t, func() bool { status(t, g.url+"/"); return g.snap().upstreams[0].Breaker.State().String() == "closed" })
	_, body := adminDo(t, g, "GET", "/circuits")
	if !strings.Contains(body, `"state":"closed"`) || !strings.Contains(body, "half_open_trials_succeeded") {
		t.Fatalf("circuit must close after successful trials: %s", body)
	}
	m := metricsText(t, g)
	for _, want := range []string{
		`flowshield_circuit_transitions_total{from="closed",reason="failure_ratio_exceeded",to="open",upstream="default"} 1`,
		`flowshield_circuit_transitions_total{from="open",reason="open_duration_elapsed",to="half_open",upstream="default"} 1`,
		`flowshield_circuit_transitions_total{from="half_open",reason="half_open_trials_succeeded",to="closed",upstream="default"} 1`,
		`flowshield_circuit_state{state="closed",upstream="default"} 1`,
	} {
		if !strings.Contains(m, want) {
			t.Errorf("missing %s", want)
		}
	}
	terminalBalanced(t, g)
}

func TestCircuitManualControlAndQueuedRejection(t *testing.T) {
	up := newPathUpstream(t)
	defer close(up.release)
	g := startGW(t, up.URL, func(c *config.Config) {
		queueCfg(c, 5, 5*time.Second)
		c.Admin.Token = adminToken
	})
	out := make(chan int, 2)
	asyncGet(t, g.url+"/block", out)
	waitFor(t, func() bool { return up.total.Load() == 1 })
	waiter := make(chan *http.Response, 1)
	go func() { r, _ := http.Get(g.url + "/x"); waiter <- r }()
	waitFor(t, func() bool { return g.sched.Waiting() == 1 })

	if r, _ := adminDo(t, g, "POST", "/circuits/default/open"); r.StatusCode != 200 {
		t.Fatal("manual open")
	}
	// Opening the circuit releases the waiter at once (it would otherwise wait for nothing).
	r := <-waiter
	if r.StatusCode != 503 || r.Header.Get(HeaderRejectReason) != "circuit_open" {
		t.Fatalf("queued request must be rejected with circuit_open: %d", r.StatusCode)
	}
	if c, reason := status(t, g.url+"/x"); c != 503 || reason != "circuit_open" {
		t.Fatal("manually opened circuit rejects")
	}
	if r, _ := adminDo(t, g, "POST", "/circuits/nope/reset"); r.StatusCode != 404 {
		t.Fatal("unknown circuit")
	}
	req, _ := http.NewRequest("POST", g.adminURL+"/circuits/default/reset", nil)
	if r, _ := do(t, req); r.StatusCode != 401 {
		t.Fatal("control endpoints require the admin token")
	}
	adminDo(t, g, "POST", "/circuits/default/reset")
	if g.snap().upstreams[0].Breaker.State().String() != "closed" {
		t.Fatal("manual reset must close")
	}
}

func TestCircuitControlRefusedWithoutToken(t *testing.T) {
	up := echoUpstream(t)
	g := startGW(t, up.URL, nil)
	req, _ := http.NewRequest("POST", g.adminURL+"/circuits/default/open", nil)
	if r, body := do(t, req); r.StatusCode != 403 || !strings.Contains(body, "admin_token_required") {
		t.Fatalf("mutations must be disabled without an admin token: %d", r.StatusCode)
	}
}

func TestLocalRejectionsDoNotTripCircuit(t *testing.T) {
	up := newPathUpstream(t)
	defer close(up.release)
	g := startGW(t, up.URL, func(c *config.Config) {
		c.Upstreams[0].MaxConcurrency = 1
		c.Upstreams[0].CircuitBreaker = &config.CircuitBreakerConfig{MinRequests: 2, FailureRatio: 0.1}
	})
	out := make(chan int, 1)
	asyncGet(t, g.url+"/block", out)
	waitFor(t, func() bool { return up.total.Load() == 1 })
	for i := 0; i < 50; i++ {
		status(t, g.url+"/x") // 503 concurrency_limit: local load shedding
	}
	if s := g.snap().upstreams[0].Breaker.State(); s.String() != "closed" {
		t.Fatalf("load shedding must never open the circuit, state %v", s)
	}
}

// ---- 6. long-lived connections ------------------------------------------------------

func TestLongLivedStreamsUseStreamSlotsAndMaxDuration(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for i := 0; ; i++ {
			if _, err := fmt.Fprintf(w, "data: %d\n\n", i); err != nil {
				return
			}
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
	}))
	defer up.Close()
	g := startGW(t, up.URL, func(c *config.Config) {
		c.Upstreams[0].MaxConcurrency = 1
		c.Workloads = []config.WorkloadConfig{{Name: "events", ProtectionPolicy: config.ProtectionPolicy{
			LongLived: &config.LongLivedConfig{MaxStreams: 2, MaxDuration: 300 * time.Millisecond}}}}
		c.Routes = []config.RouteConfig{{Name: "sse", PathPrefix: "/events", Workload: "events"}}
	})
	open := func() (*http.Response, error) { return http.Get(g.url + "/events") }
	r1, _ := open()
	r2, _ := open()
	if r1.StatusCode != 200 || r2.StatusCode != 200 {
		t.Fatal("two streams allowed")
	}
	if code, reason := status(t, g.url+"/events"); code != 503 || reason != "stream_limit" {
		t.Fatalf("third stream: %d %s", code, reason)
	}
	// Streams do not hold the (limit 1) upstream concurrency permit.
	if g.snap().upstreams[0].Limiter.InFlight() != 0 {
		t.Fatal("streams must not consume concurrency permits")
	}
	start := time.Now()
	io.Copy(io.Discard, r1.Body) // ends when max_duration closes the stream
	r1.Body.Close()
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("max_duration not enforced (%v)", d)
	}
	io.Copy(io.Discard, r2.Body)
	r2.Body.Close()
	waitFor(t, func() bool { return g.snap().workloads[0].Streams.InFlight() == 0 })
	// Long-lived requests never feed the adaptive controllers.
	if s := g.snap().upstreams[0].Controller.Snapshot(); s.LastWindow.Samples != 0 {
		t.Fatalf("stream durations must not be latency samples: %+v", s.LastWindow)
	}
}

// ---- 7. lifecycle, leaks and memory under sustained overload ----------------------

func TestNoLeaksUnderMixedChaos(t *testing.T) {
	var calls atomic.Int64
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		switch n % 7 {
		case 0:
			w.WriteHeader(502)
		case 1:
			conn, _, _ := http.NewResponseController(w).Hijack() // abort
			conn.Close()
			return
		}
		select {
		case <-time.After(time.Duration(n%5) * time.Millisecond):
		case <-r.Context().Done():
		}
		w.Write([]byte("ok"))
	}))
	defer up.Close()
	g := startGW(t, up.URL, func(c *config.Config) {
		c.Upstreams[0].MaxConcurrency = 6
		c.Upstreams[0].CircuitBreaker = &config.CircuitBreakerConfig{MinRequests: 1000} // keep closed
		c.Budgets = []config.BudgetConfig{{Name: "b", MaxConcurrency: 4}}
		c.Limits.Queue.MaxTotal = 40
		c.Workloads = []config.WorkloadConfig{
			{Name: "default", ProtectionPolicy: config.ProtectionPolicy{Admission: config.AdmissionQueue,
				Queue: &config.QueueConfig{MaxLength: 20, MaxWait: 5 * time.Millisecond}}},
			{Name: "shared", MaxConcurrency: 3, Budgets: []config.BudgetRef{{Name: "b", Cost: 2}},
				ProtectionPolicy: config.ProtectionPolicy{Admission: config.AdmissionQueue, Priority: config.PriorityHigh,
					Deadline: 20 * time.Millisecond, Queue: &config.QueueConfig{MaxLength: 20, MaxWait: 50 * time.Millisecond, Strategy: "lifo"}}},
		}
		c.Routes = []config.RouteConfig{{Name: "s", PathPrefix: "/s/", Workload: "shared", MaxConcurrency: 4}}
	})
	baseline := runtime.NumGoroutine()
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 100}}
	var wg sync.WaitGroup
	sem := make(chan struct{}, 64) // sustained overload: 64 concurrent clients vs 6 slots
	for i := 0; i < 3000; i++ {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()
			path := "/x"
			if i%2 == 0 {
				path = "/s/x"
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(2+i%60)*time.Millisecond)
			defer cancel()
			req, _ := http.NewRequestWithContext(ctx, "GET", g.url+path, nil)
			if r, err := client.Do(req); err == nil {
				io.Copy(io.Discard, r.Body)
				r.Body.Close()
			}
		}(i)
	}
	wg.Wait()
	waitFor(t, func() bool {
		return g.snap().upstreams[0].Limiter.InFlight() == 0 && g.snap().budgets[0].Limiter.InFlight() == 0 &&
			g.snap().routes[0].Limiter.InFlight() == 0 && g.sched.Waiting() == 0
	})
	for _, wl := range g.snap().workloads {
		if wl.Limiter != nil && wl.Limiter.InFlight() != 0 {
			t.Fatal("workload permit leaked")
		}
	}
	terminalBalanced(t, g)
	client.CloseIdleConnections()
	waitFor(t, func() bool { return runtime.NumGoroutine() < baseline+20 })
	m := metricsText(t, g)
	states := map[string]float64{}
	for _, st := range TerminalStates() {
		for _, l := range strings.Split(m, "\n") {
			if strings.HasPrefix(l, "flowshield_requests_terminal_total{") && strings.Contains(l, `state="`+st+`"`) {
				var f float64
				fmt.Sscan(l[strings.LastIndexByte(l, ' ')+1:], &f)
				states[st] += f
			}
		}
	}
	t.Logf("terminal states: %v", states)
	for _, st := range []string{"completed", "rejected", "cancelled", "timed_out", "failed"} {
		if states[st] == 0 {
			t.Errorf("chaos did not exercise terminal state %q", st)
		}
	}
}

func TestStatusAndQueuesEndpoints(t *testing.T) {
	up := echoUpstream(t)
	g := startGW(t, up.URL, func(c *config.Config) {
		c.Admin.Token = adminToken
		c.Budgets = []config.BudgetConfig{{Name: "db", MaxConcurrency: 3}}
		c.Workloads = []config.WorkloadConfig{{Name: "w", Budgets: []config.BudgetRef{{Name: "db"}},
			ProtectionPolicy: config.ProtectionPolicy{Admission: config.AdmissionQueue}}}
		c.Routes = []config.RouteConfig{{Name: "r", Path: "/r/{id}", Workload: "w",
			Headers: map[string]string{"X-Secret": "value-not-shown"}}}
	})
	_, body := adminDo(t, g, "GET", "/status")
	if strings.Contains(body, "value-not-shown") {
		t.Fatal("header condition values must not be exposed")
	}
	var st map[string]any
	if err := json.Unmarshal([]byte(body), &st); err != nil || st["workloads"] == nil || st["budgets"] == nil {
		t.Fatalf("status: %v %s", err, body)
	}
	_, body = adminDo(t, g, "GET", "/queues")
	if !strings.Contains(body, `"name":"w"`) || !strings.Contains(body, `"max_length":128`) {
		t.Fatalf("queues: %s", body)
	}
}
