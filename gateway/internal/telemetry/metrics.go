// Package telemetry defines the gateway's Prometheus metrics.
//
// Gateway rejections (429/503/413/… produced by FlowShield) and upstream
// errors (502/504 produced because the upstream failed, or 5xx returned by the
// upstream) are recorded in *different* series and outcomes, so they are never
// confused. Label values come from configuration or closed enumerations only.
package telemetry

import (
	"runtime"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"

	"flowshield/gateway/internal/admission"
	"flowshield/gateway/internal/control"
)

// Outcomes of a request that reached the end of the pipeline.
const (
	OutcomeSuccess         = "success"          // upstream responded < 500
	OutcomeUpstream5xx     = "upstream_5xx"     // upstream responded >= 500 (passed through)
	OutcomeUpstreamError   = "upstream_error"   // gateway produced 502/504 because the upstream failed
	OutcomeRejected        = "rejected"         // gateway rejected before/while forwarding (429/503/413/...)
	OutcomeClientCancelled = "client_cancelled" // client went away
)

var latencyBuckets = []float64{.0005, .001, .0025, .005, .01, .025, .05, .075, .1, .15, .25, .5, .75, 1, 1.5, 2.5, 5, 10, 30, 60}
var overheadBuckets = []float64{.00001, .000025, .00005, .0001, .00025, .0005, .001, .0025, .005, .01, .025, .1}

type Metrics struct {
	Registry *prometheus.Registry

	Incoming       *prometheus.CounterVec
	Admitted       *prometheus.CounterVec
	Completed      *prometheus.CounterVec
	Rejections     *prometheus.CounterVec
	UpstreamErrors *prometheus.CounterVec
	Duration       *prometheus.HistogramVec
	UpstreamTime   *prometheus.HistogramVec
	Overhead       *prometheus.HistogramVec
	ConnActive     prometheus.Gauge
	ConnRejected   prometheus.Counter
	ConfigInfo     *prometheus.GaugeVec
	Draining       prometheus.Gauge
	LimitChanges   *prometheus.CounterVec
	Decisions      *prometheus.CounterVec
	// Phase 4
	WorkloadRejections  *prometheus.CounterVec
	QueueEvents         *prometheus.CounterVec
	QueueWait           *prometheus.HistogramVec
	CircuitTransitions  *prometheus.CounterVec
	Terminal            *prometheus.CounterVec
	LifecycleViolations *prometheus.CounterVec
	// Phase 5: configuration reloads and control-plane synchronisation.
	ConfigReloads     *prometheus.CounterVec
	ConfigSync        *prometheus.CounterVec
	ConfigLastSync    prometheus.Gauge
	ConfigLastApplied prometheus.Gauge
	ConfigActive      *prometheus.GaugeVec
	Configured        prometheus.Gauge
}

func New(version string) *Metrics {
	r := prometheus.NewRegistry()
	m := &Metrics{
		Registry: r,
		Incoming: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "flowshield_requests_incoming_total", Help: "Requests received by the proxy listener."}, []string{"route"}),
		Admitted: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "flowshield_requests_admitted_total", Help: "Requests that passed admission and were forwarded."}, []string{"route", "upstream"}),
		Completed: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "flowshield_requests_completed_total", Help: "Requests finished, by outcome."}, []string{"route", "outcome", "code"}),
		Rejections: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "flowshield_rejections_total", Help: "Requests rejected by the gateway (never counted as upstream errors)."}, []string{"route", "reason"}),
		UpstreamErrors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "flowshield_upstream_errors_total", Help: "Upstream transport failures (gateway answered 502/504)."}, []string{"upstream", "kind"}),
		Duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "flowshield_request_duration_seconds", Help: "Total time in the gateway per request, by outcome.",
			Buckets: latencyBuckets}, []string{"route", "outcome"}),
		UpstreamTime: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "flowshield_upstream_duration_seconds", Help: "Time from dispatch to upstream response headers.",
			Buckets: latencyBuckets}, []string{"upstream"}),
		Overhead: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "flowshield_gateway_overhead_seconds", Help: "Gateway processing time before the request is dispatched upstream (validation, classification, admission).",
			Buckets: overheadBuckets}, []string{"route"}),
		ConnActive:   prometheus.NewGauge(prometheus.GaugeOpts{Name: "flowshield_connections_active", Help: "Open client connections."}),
		ConnRejected: prometheus.NewCounter(prometheus.CounterOpts{Name: "flowshield_connections_rejected_total", Help: "Client connections closed because server.max_connections was reached."}),
		ConfigInfo:   prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "flowshield_config_info", Help: "Active configuration (value 1)."}, []string{"hash", "mode"}),
		Draining:     prometheus.NewGauge(prometheus.GaugeOpts{Name: "flowshield_draining", Help: "1 while the gateway is shutting down."}),
		LimitChanges: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "flowshield_limit_changes_total", Help: "Concurrency limit changes, by direction and reason."}, []string{"scope", "direction", "reason"}),
		Decisions: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "flowshield_controller_decisions_total", Help: "Controller window decisions (including holds), by reason."}, []string{"scope", "reason"}),
	}
	m.WorkloadRejections = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "flowshield_workload_rejections_total", Help: "Gateway rejections by workload group and reason."}, []string{"workload", "reason"})
	m.QueueEvents = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "flowshield_queue_events_total", Help: "Queue events: enqueued, and how waiters left (granted, timeout, deadline, cancelled, overflow, rejected)."}, []string{"workload", "event"})
	m.QueueWait = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "flowshield_queue_wait_seconds", Help: "Time spent waiting in the queue, by how the waiter left.",
		Buckets: []float64{.001, .0025, .005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10}}, []string{"workload", "outcome"})
	m.CircuitTransitions = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "flowshield_circuit_transitions_total", Help: "Circuit breaker state changes."}, []string{"upstream", "from", "to", "reason"})
	m.Terminal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "flowshield_requests_terminal_total", Help: "Requests by terminal lifecycle state (each request counted once)."}, []string{"route", "workload", "state"})
	m.LifecycleViolations = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "flowshield_lifecycle_violations_total", Help: "Illegal request lifecycle transitions (should always be 0)."}, []string{"from", "to"})
	m.ConfigReloads = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "flowshield_config_reloads_total", Help: "Configuration reload attempts by source and result (applied, rejected, unchanged)."}, []string{"source", "result"})
	m.ConfigSync = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "flowshield_config_sync_total", Help: "Control-plane synchronisation attempts by result (updated, not_modified, error, invalid)."}, []string{"result"})
	m.ConfigLastSync = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "flowshield_config_sync_last_success_timestamp_seconds", Help: "Unix time of the last successful control-plane poll (0: never)."})
	m.ConfigLastApplied = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "flowshield_config_last_applied_timestamp_seconds", Help: "Unix time the active configuration was applied."})
	m.ConfigActive = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "flowshield_config_active_info", Help: "Active configuration revision and its source (local, cache, control_plane); value 1."}, []string{"source", "revision"})
	m.Configured = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "flowshield_configured", Help: "1 when the gateway has a valid routing configuration; 0 while it fails closed (cold start without configuration)."})
	r.MustRegister(m.ConfigReloads, m.ConfigSync, m.ConfigLastSync, m.ConfigLastApplied, m.ConfigActive, m.Configured)
	r.MustRegister(m.WorkloadRejections, m.QueueEvents, m.QueueWait, m.CircuitTransitions, m.Terminal, m.LifecycleViolations)
	r.MustRegister(m.Incoming, m.Admitted, m.Completed, m.Rejections, m.UpstreamErrors, m.Duration,
		m.UpstreamTime, m.Overhead, m.ConnActive, m.ConnRejected, m.ConfigInfo, m.Draining, m.LimitChanges, m.Decisions,
		collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	build := prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "flowshield_build_info", Help: "Build information."}, []string{"version", "go_version"})
	build.WithLabelValues(version, runtime.Version()).Set(1)
	r.MustRegister(build)
	return m
}

// RegisterLimiters exports live in-flight counts of admission scopes. The
// function is called at scrape time, so it always reflects the active configuration.
func (m *Metrics) RegisterLimiters(limiters func() []*admission.Limiter) {
	m.Registry.MustRegister(&limiterCollector{limiters: limiters})
}

var inflightDesc = prometheus.NewDesc("flowshield_inflight", "Requests currently holding a concurrency permit.", []string{"scope"}, nil)

type limiterCollector struct{ limiters func() []*admission.Limiter }

func (c *limiterCollector) Describe(ch chan<- *prometheus.Desc) { ch <- inflightDesc }
func (c *limiterCollector) Collect(ch chan<- prometheus.Metric) {
	for _, l := range c.limiters() {
		ch <- prometheus.MustNewConstMetric(inflightDesc, prometheus.GaugeValue, float64(l.InFlight()), l.Name())
	}
}

// RegisterControllers exports the active controllers' state at scrape time.
func (m *Metrics) RegisterControllers(cs func() []*control.Controller) {
	m.Registry.MustRegister(&controllerCollector{cs: cs})
}

var (
	limitDesc       = prometheus.NewDesc("flowshield_concurrency_limit", "Enforced concurrency limit (admission).", []string{"scope", "algorithm", "mode"}, nil)
	recommendedDesc = prometheus.NewDesc("flowshield_concurrency_recommended", "Controller limit (the recommendation in observe mode).", []string{"scope", "algorithm", "mode"}, nil)
	boundsDesc      = prometheus.NewDesc("flowshield_concurrency_bound", "Configured min/max limit.", []string{"scope", "bound"}, nil)
	stateDesc       = prometheus.NewDesc("flowshield_controller_state", "Controller state (1 for the current state).", []string{"scope", "state"}, nil)
	capacityDesc    = prometheus.NewDesc("flowshield_capacity_estimate", "Passive capacity estimate for observed traffic.", []string{"scope", "kind", "quantity"}, nil)
	confidenceDesc  = prometheus.NewDesc("flowshield_capacity_confidence", "Estimate confidence: 0 none, 1 low, 2 medium (lower bound), 3 high.", []string{"scope"}, nil)
	ageDesc         = prometheus.NewDesc("flowshield_controller_sample_age_seconds", "Age of the newest sample (telemetry freshness); -1 if none yet.", []string{"scope"}, nil)
	windowLatDesc   = prometheus.NewDesc("flowshield_controller_latency_seconds", "Latest window upstream latency (p50, configured percentile) and baseline.", []string{"scope", "kind"}, nil)
	oscDesc         = prometheus.NewDesc("flowshield_controller_oscillation_ratio", "Share of direction reversals among the last 20 limit changes.", []string{"scope"}, nil)
)

var confidenceValue = map[control.Confidence]float64{control.ConfidenceNone: 0, control.ConfidenceLow: 1,
	control.ConfidenceMedium: 2, control.ConfidenceHigh: 3}

var allStates = []control.State{control.StateWarmingUp, control.StateSteady, control.StateIncreasing, control.StateDecreasing,
	control.StateCooldown, control.StateInsufficientData, control.StateStale, control.StateFixed}

type controllerCollector struct{ cs func() []*control.Controller }

func (c *controllerCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{limitDesc, recommendedDesc, boundsDesc, stateDesc, capacityDesc, confidenceDesc, ageDesc, windowLatDesc, oscDesc} {
		ch <- d
	}
}

func (c *controllerCollector) Collect(ch chan<- prometheus.Metric) {
	g := prometheus.GaugeValue
	for _, ctl := range c.cs() {
		s := ctl.Snapshot()
		ch <- prometheus.MustNewConstMetric(limitDesc, g, float64(s.EnforcedLimit), s.Scope, s.Algorithm, s.Mode)
		ch <- prometheus.MustNewConstMetric(recommendedDesc, g, float64(s.Limit), s.Scope, s.Algorithm, s.Mode)
		ch <- prometheus.MustNewConstMetric(boundsDesc, g, float64(s.Config.MinLimit), s.Scope, "min")
		ch <- prometheus.MustNewConstMetric(boundsDesc, g, float64(s.Config.MaxLimit), s.Scope, "max")
		for _, st := range allStates {
			v := 0.0
			if st == s.State {
				v = 1
			}
			ch <- prometheus.MustNewConstMetric(stateDesc, g, v, s.Scope, string(st))
		}
		e := s.Estimate
		ch <- prometheus.MustNewConstMetric(capacityDesc, g, float64(e.SafeConcurrency), s.Scope, e.Kind, "safe_concurrency")
		ch <- prometheus.MustNewConstMetric(capacityDesc, g, e.LittleConcurrency, s.Scope, e.Kind, "little_concurrency")
		ch <- prometheus.MustNewConstMetric(capacityDesc, g, e.PeakGoodputRPS, s.Scope, e.Kind, "peak_goodput_rps")
		ch <- prometheus.MustNewConstMetric(confidenceDesc, g, confidenceValue[e.Confidence], s.Scope)
		age := -1.0
		if s.WindowsEvaluated > 0 || e.LastSampleAge > 0 {
			age = e.LastSampleAge.Seconds()
		}
		ch <- prometheus.MustNewConstMetric(ageDesc, g, age, s.Scope)
		ch <- prometheus.MustNewConstMetric(windowLatDesc, g, s.LastWindow.P50.Seconds(), s.Scope, "p50")
		ch <- prometheus.MustNewConstMetric(windowLatDesc, g, s.LastWindow.PX.Seconds(), s.Scope, "px")
		ch <- prometheus.MustNewConstMetric(windowLatDesc, g, e.BaselineLatency.Seconds(), s.Scope, "baseline")
		ch <- prometheus.MustNewConstMetric(oscDesc, g, s.Oscillation, s.Scope)
	}
}

// CodeClass maps a status code to a bounded label value.
func CodeClass(code int) string {
	switch {
	case code == 0:
		return "none"
	case code < 200:
		return "1xx"
	case code < 300:
		return "2xx"
	case code < 400:
		return "3xx"
	case code < 500:
		return "4xx"
	default:
		return "5xx"
	}
}

// ---- Phase 4 collectors -------------------------------------------------------------

// QueueStat is the part of a queue snapshot exported as metrics.
type QueueStat struct {
	Name      string
	Length    int
	MaxLength int
}

// CircuitStat is a breaker's state for metrics (0 closed, 1 open, 2 half-open).
type CircuitStat struct {
	Name  string
	State int
}

// ClientTableStat describes a per-client rate-limit table.
type ClientTableStat struct {
	Workload  string
	Tracked   int
	Capacity  int
	Evictions int64
	Expired   int64
}

var (
	queueLenDesc     = prometheus.NewDesc("flowshield_queue_length", "Requests waiting in a workload queue.", []string{"workload"}, nil)
	queueCapDesc     = prometheus.NewDesc("flowshield_queue_capacity", "Maximum waiters of a workload queue.", []string{"workload"}, nil)
	circuitDesc      = prometheus.NewDesc("flowshield_circuit_state", "Circuit breaker state (1 for the current state).", []string{"upstream", "state"}, nil)
	clientsDesc      = prometheus.NewDesc("flowshield_rate_limit_clients", "Tracked clients of a per-client rate limit.", []string{"workload"}, nil)
	clientsCapDesc   = prometheus.NewDesc("flowshield_rate_limit_clients_capacity", "Maximum tracked clients.", []string{"workload"}, nil)
	clientsEvictDesc = prometheus.NewDesc("flowshield_rate_limit_clients_dropped_total", "Client entries dropped (evicted when full, or expired when idle).", []string{"workload", "cause"}, nil)
)

type funcCollector struct {
	descs   []*prometheus.Desc
	collect func(ch chan<- prometheus.Metric)
}

func (c funcCollector) Describe(ch chan<- *prometheus.Desc) {
	for _, d := range c.descs {
		ch <- d
	}
}
func (c funcCollector) Collect(ch chan<- prometheus.Metric) { c.collect(ch) }

// RegisterTraffic exports queue, circuit and client-table state at scrape time.
func (m *Metrics) RegisterTraffic(queues func() []QueueStat, circuits func() []CircuitStat, clients func() []ClientTableStat) {
	m.Registry.MustRegister(funcCollector{
		descs: []*prometheus.Desc{queueLenDesc, queueCapDesc, circuitDesc, clientsDesc, clientsCapDesc, clientsEvictDesc},
		collect: func(ch chan<- prometheus.Metric) {
			for _, q := range queues() {
				ch <- prometheus.MustNewConstMetric(queueLenDesc, prometheus.GaugeValue, float64(q.Length), q.Name)
				ch <- prometheus.MustNewConstMetric(queueCapDesc, prometheus.GaugeValue, float64(q.MaxLength), q.Name)
			}
			for _, c := range circuits() {
				for i, name := range []string{"closed", "open", "half_open"} {
					v := 0.0
					if c.State == i {
						v = 1
					}
					ch <- prometheus.MustNewConstMetric(circuitDesc, prometheus.GaugeValue, v, c.Name, name)
				}
			}
			for _, c := range clients() {
				ch <- prometheus.MustNewConstMetric(clientsDesc, prometheus.GaugeValue, float64(c.Tracked), c.Workload)
				ch <- prometheus.MustNewConstMetric(clientsCapDesc, prometheus.GaugeValue, float64(c.Capacity), c.Workload)
				ch <- prometheus.MustNewConstMetric(clientsEvictDesc, prometheus.CounterValue, float64(c.Evictions), c.Workload, "evicted")
				ch <- prometheus.MustNewConstMetric(clientsEvictDesc, prometheus.CounterValue, float64(c.Expired), c.Workload, "expired")
			}
		},
	})
}
