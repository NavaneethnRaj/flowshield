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
	}
	r.MustRegister(m.Incoming, m.Admitted, m.Completed, m.Rejections, m.UpstreamErrors, m.Duration,
		m.UpstreamTime, m.Overhead, m.ConnActive, m.ConnRejected, m.ConfigInfo, m.Draining,
		collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	build := prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "flowshield_build_info", Help: "Build information."}, []string{"version", "go_version"})
	build.WithLabelValues(version, runtime.Version()).Set(1)
	r.MustRegister(build)
	return m
}

// RegisterLimiters exports live in-flight counts and limits of admission scopes.
func (m *Metrics) RegisterLimiters(limiters []*admission.Limiter) {
	m.Registry.MustRegister(&limiterCollector{limiters: limiters})
}

var (
	inflightDesc = prometheus.NewDesc("flowshield_inflight", "Requests currently holding a concurrency permit.", []string{"scope"}, nil)
	limitDesc    = prometheus.NewDesc("flowshield_concurrency_limit", "Configured concurrency limit.", []string{"scope", "algorithm"}, nil)
)

type limiterCollector struct{ limiters []*admission.Limiter }

func (c *limiterCollector) Describe(ch chan<- *prometheus.Desc) { ch <- inflightDesc; ch <- limitDesc }
func (c *limiterCollector) Collect(ch chan<- prometheus.Metric) {
	for _, l := range c.limiters {
		ch <- prometheus.MustNewConstMetric(inflightDesc, prometheus.GaugeValue, float64(l.InFlight()), l.Name())
		ch <- prometheus.MustNewConstMetric(limitDesc, prometheus.GaugeValue, float64(l.Limit()), l.Name(), "fixed")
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
