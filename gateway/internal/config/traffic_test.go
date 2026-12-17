package config

import (
	"os"
	"strings"
	"testing"
	"time"
)

const trafficYAML = `
upstreams:
  - name: app
    url: http://app:8000
    rate_limit: {rps: 100, burst: 10}
    circuit_breaker: {min_requests: 5}
limits:
  queue: {max_total: 500, aging_interval: 50ms}
  circuit_breaker: {open_duration: 2s}
policies:
  - name: interactive
    admission: queue
    queue: {max_length: 50, max_wait: 100ms}
    priority: high
    weight: 3
    deadline: 2s
    client_rate_limit: {rps: 5, burst: 10}
budgets:
  - {name: database, max_concurrency: 8}
  - {name: search, concurrency: {algorithm: aimd}}
workloads:
  - name: checkout
    policy: interactive
    priority: critical          # overrides the policy
    queue: {max_wait: 300ms}    # partial override: max_length stays 50
    max_concurrency: 20
    budgets: [{name: database, cost: 2}, {name: search}]
  - name: events
    long_lived: {max_streams: 50}
routes:
  - name: order
    path: /api/orders/{id}
    methods: [GET]
    hosts: [Shop.Example.com]
    headers: {X-Tier: gold}
    workload: checkout
  - name: stream
    path_prefix: /events/
    workload: events
`

func TestTrafficConfigResolution(t *testing.T) {
	c, err := Load(env("FLOWSHIELD_CONFIG_FILE=" + writeFile(t, trafficYAML)))
	if err != nil {
		t.Fatal(err)
	}
	ws := map[string]Workload{}
	for _, w := range c.ResolvedWorkloads() {
		ws[w.Name] = w
	}
	if len(ws) != 3 {
		t.Fatalf("want checkout, events and the implicit default workload: %v", ws)
	}
	co := ws["checkout"]
	if co.Admission != AdmissionQueue || co.Priority != PriorityCritical || co.Level != 0 || co.Weight != 3 ||
		co.Queue.MaxLength != 50 || co.Queue.MaxWait != 300*time.Millisecond || co.Queue.Strategy != QueueFIFO ||
		co.Deadline != 2*time.Second || co.ClientRateLimit == nil || co.ClientRateLimit.RPS != 5 {
		t.Fatalf("checkout not resolved from policy + overrides: %+v", co)
	}
	if co.Concurrency == nil || co.Concurrency.Algorithm != AlgorithmFixed || co.Concurrency.MaxLimit != 20 {
		t.Fatalf("workload max_concurrency must create a fixed scope: %+v", co.Concurrency)
	}
	if len(co.Budgets) != 2 || co.Budgets[0].Name != "database" || co.Budgets[0].Cost != 2 || co.Budgets[1].Cost != 1 {
		t.Fatalf("budgets sorted by name, cost defaulted to 1: %+v", co.Budgets)
	}
	ev := ws["events"]
	if ev.LongLived == nil || ev.LongLived.MaxStreams != 50 || ev.LongLived.MaxDuration != time.Hour {
		t.Fatalf("long-lived defaults: %+v", ev.LongLived)
	}
	def := ws["default"]
	if def.Admission != AdmissionReject || def.Priority != PriorityNormal || def.Weight != 1 || def.Concurrency != nil {
		t.Fatalf("default workload must keep Phase 3 behaviour (no queue, normal priority): %+v", def)
	}
	if b := c.BudgetConcurrency(1); b.Algorithm != AlgorithmAIMD || b.MaxLimit != 256 {
		t.Fatalf("adaptive budget: %+v", b)
	}
	cb := c.EffectiveCircuitBreaker(0)
	if !cb.On() || cb.MinRequests != 5 || cb.OpenDuration != 2*time.Second || cb.FailureRatio != 0.5 {
		t.Fatalf("breaker precedence upstream > limits > defaults: %+v", cb)
	}
}

func TestTrafficEnv(t *testing.T) {
	c, err := Load(env("FLOWSHIELD_UPSTREAM_URL=http://b:1", "FLOWSHIELD_ADMISSION=queue",
		"FLOWSHIELD_QUEUE_MAX_LENGTH=64", "FLOWSHIELD_QUEUE_MAX_WAIT=150ms",
		"FLOWSHIELD_CLIENT_RATE_LIMIT_RPS=20", "FLOWSHIELD_CLIENT_RATE_LIMIT_BURST=40",
		"FLOWSHIELD_CLIENT_IDENTITY=header:X-Client-Id", "FLOWSHIELD_CIRCUIT_BREAKER=false"))
	if err != nil {
		t.Fatal(err)
	}
	w := c.ResolvedWorkloads()[0]
	if w.Name != "default" || w.Admission != AdmissionQueue || w.Queue.MaxLength != 64 || w.Queue.MaxWait != 150*time.Millisecond ||
		w.ClientRateLimit.RPS != 20 || w.ClientRateLimit.Burst != 40 {
		t.Fatalf("env not applied to the default workload: %+v", w)
	}
	if c.Limits.ClientIdentityHeader() != "X-Client-Id" || c.EffectiveCircuitBreaker(0).On() {
		t.Fatal("client identity / breaker env not applied")
	}
}

func TestTrafficValidation(t *testing.T) {
	cases := map[string]string{
		"unknown policy":      "workloads: [{name: w, policy: nope}]",
		"unknown budget":      "workloads: [{name: w, budgets: [{name: nope}]}]",
		"unknown workload":    "routes: [{name: r, path_prefix: /, workload: nope}]",
		"bad priority":        "workloads: [{name: w, priority: urgent}]",
		"bad admission":       "workloads: [{name: w, admission: maybe}]",
		"bad strategy":        "workloads: [{name: w, queue: {strategy: random}}]",
		"queue too long":      "workloads: [{name: w, queue: {max_length: 1000000}}]",
		"budget no limit":     "budgets: [{name: b}]",
		"cost over budget":    "budgets: [{name: b, max_concurrency: 2}]\nworkloads: [{name: w, budgets: [{name: b, cost: 3}]}]",
		"duplicate workload":  "workloads: [{name: w}, {name: w}]",
		"bad name":            "workloads: [{name: 'a b'}]",
		"path and prefix":     "routes: [{name: r, path: /a, path_prefix: /a}]",
		"bad template":        "routes: [{name: r, path: '/a/{*}/b'}]",
		"brace in segment":    "routes: [{name: r, path: '/a/x{id}'}]",
		"bad header":          "routes: [{name: r, path_prefix: /, headers: {'X Bad': v}}]",
		"bad header source":   "routes: [{name: r, path_prefix: /, header_source: client}]",
		"bad host":            "routes: [{name: r, path_prefix: /, hosts: ['a.com:80']}]",
		"bad identity":        "limits: {client_identity: cookie}",
		"breaker ratio":       "limits: {circuit_breaker: {failure_ratio: 2}}",
		"breaker status":      "limits: {circuit_breaker: {failure_statuses: [404]}}",
		"queue without total": "limits: {queue: {max_total: 0}}\nworkloads: [{name: w, admission: queue}]",
		"client rl no burst":  "workloads: [{name: w, client_rate_limit: {rps: 5}}]",
		"long-lived duration": "limits: {long_lived: {max_streams: 1, max_duration: -1s}}",
		"starvation guard":    "limits: {queue: {starvation_guard: 1}}",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			y := "upstreams: [{name: u, url: 'http://u:1'}]\n" + body
			_, err := Load(env("FLOWSHIELD_CONFIG_FILE=" + writeFile(t, y)))
			if err == nil {
				t.Fatalf("expected a validation error for:\n%s", y)
			}
			t.Log(err)
		})
	}
}

func TestRouteTemplates(t *testing.T) {
	segs, err := ParseRouteTemplate("/api/events/{id}/seats/{*rest}")
	if err != nil || len(segs) != 5 || segs[2].Kind != SegParam || segs[4].Kind != SegCatchAll || segs[4].Value != "rest" {
		t.Fatalf("parse: %v %+v", err, segs)
	}
	for _, bad := range []string{"api", "/a//b", "/a/../b", "/{}", "/{a-b}", "/{*}/x", strings.Repeat("/a", 600)} {
		if _, err := ParseRouteTemplate(bad); err == nil {
			t.Errorf("%q must be rejected", bad)
		}
	}
}

// The shipped example and benchmark configurations must stay valid. They live
// outside the gateway module (skipped when only gateway/ is available, as in
// the Docker test stage).
func TestShippedConfigFilesLoad(t *testing.T) {
	for _, p := range []string{"../../../configs/gateway.example.yaml", "../../../configs/bench/phase4-workloads.yaml"} {
		if _, err := os.Stat(p); err != nil {
			t.Skipf("%s not available: %v", p, err)
		}
		env := []string{"FLOWSHIELD_CONFIG_FILE=" + p}
		if strings.Contains(p, "bench") {
			env = append(env, "FLOWSHIELD_UPSTREAM_URL=http://demo-backend:8000")
		}
		if _, err := Load(env); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
}
