package gateway

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httputil"
	"strings"
	"sync/atomic"
	"time"

	"flowshield/gateway/internal/admission"
	"flowshield/gateway/internal/circuit"
	"flowshield/gateway/internal/control"
	"flowshield/gateway/internal/queue"
	"flowshield/gateway/internal/telemetry"
)

type ctxKey struct{}

// reqState travels with the request through the reverse proxy.
type reqState struct {
	start           time.Time
	dispatched      time.Time
	upstreamHeaders time.Time
	requestID       string
	sn              *snapshot // configuration the request was classified with
	route           *Route
	bodyTooLarge    atomic.Bool // written by the transport's body-writer goroutine
	clientBodyErr   atomic.Bool // the client's request body could not be read (malformed/aborted)
	// set by the error handler
	errKind UpstreamErrorKind
	errCode int
	outcome string
	// controlled scopes held and their in-flight counts at admission
	scopes    []scopeSample
	stage     stage
	longLived bool
	breaker   *circuit.Breaker // set while a breaker ticket is outstanding
	ticket    circuit.Ticket
}

type scopeSample struct {
	c        *control.Controller
	inflight int64
}

func stateFrom(ctx context.Context) *reqState {
	st, _ := ctx.Value(ctxKey{}).(*reqState)
	return st
}

// statusWriter records the final status code. Unwrap lets
// http.ResponseController reach Flush/Hijack on the underlying writer, which
// the reverse proxy needs for streaming and protocol upgrades.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if code >= 200 && w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// limitedBody enforces the body-size limit on streamed bodies (chunked or
// lying Content-Length) and remembers that it tripped.
type limitedBody struct {
	rc        io.ReadCloser
	remaining int64
	st        *reqState
}

func (b *limitedBody) Read(p []byte) (int, error) {
	if b.remaining <= 0 {
		// Probe one byte: exactly-at-limit bodies are fine.
		var one [1]byte
		n, err := b.rc.Read(one[:])
		if n > 0 {
			b.st.bodyTooLarge.Store(true)
			return 0, errBodyTooLarge
		}
		return 0, err
	}
	if int64(len(p)) > b.remaining {
		p = p[:b.remaining]
	}
	n, err := b.rc.Read(p)
	b.remaining -= int64(n)
	if err != nil && err != io.EOF {
		b.st.clientBodyErr.Store(true)
	}
	return n, err
}

func (b *limitedBody) Close() error { return b.rc.Close() }

func (g *Gateway) newReverseProxy(u *Upstream) *httputil.ReverseProxy {
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(u.Target) // destination comes from configuration only
			if u.PreserveHost {
				pr.Out.Host = pr.In.Host
			}
			g.trust.setForwarded(pr.In, pr.Out)
			if st := stateFrom(pr.In.Context()); st != nil {
				pr.Out.Header.Set(g.cfg.RequestID.Header, st.requestID)
			}
		},
		Transport:     instrumentedTransport{base: u.transport, g: g},
		BufferPool:    g.buffers,
		FlushInterval: -1, // stream: flush every write (SSE, chunked, long polling)
		ErrorLog:      slog.NewLogLogger(g.log.Handler(), slog.LevelDebug),
		ModifyResponse: func(resp *http.Response) error {
			if st := stateFrom(resp.Request.Context()); st != nil {
				resp.Header.Set(g.cfg.RequestID.Header, st.requestID)
			}
			return nil
		},
		ErrorHandler: g.proxyError,
	}
}

// proxyError maps transport failures to responses. It distinguishes the
// gateway's own body-limit rejection, client cancellation and true upstream
// failures; only the last are recorded as upstream errors.
func (g *Gateway) proxyError(w http.ResponseWriter, r *http.Request, err error) {
	st := stateFrom(r.Context())
	w.Header().Set(g.cfg.RequestID.Header, st.requestID)
	switch {
	case st.bodyTooLarge.Load():
		st.outcome = telemetry.OutcomeRejected
		st.errCode = writeRejection(w, ReasonBodyTooLarge, 0, st.requestID)
		g.metrics.Rejections.WithLabelValues(st.route.Name, string(ReasonBodyTooLarge)).Inc()
		g.metrics.WorkloadRejections.WithLabelValues(st.route.Workload.Name, string(ReasonBodyTooLarge)).Inc()
		return
	case errors.Is(err, context.Canceled) && r.Context().Err() != nil && !errors.Is(context.Cause(r.Context()), errRequestTimeout):
		st.outcome = telemetry.OutcomeClientCancelled
		st.errCode = 499 // logged only; nothing is sent to a departed client
		return
	case st.clientBodyErr.Load():
		// Malformed or truncated request body from the client (e.g. bad chunk
		// framing): a client error, not an upstream failure. The upstream may
		// have received a truncated request, which it sees as an aborted upload.
		st.outcome = telemetry.OutcomeRejected
		st.errCode = writeRejection(w, ReasonInvalidRequest, 0, st.requestID)
		g.metrics.Rejections.WithLabelValues(st.route.Name, string(ReasonInvalidRequest)).Inc()
		g.metrics.WorkloadRejections.WithLabelValues(st.route.Workload.Name, string(ReasonInvalidRequest)).Inc()
		return
	}
	kind := classifyTransportError(err, r.Context())
	code := http.StatusBadGateway
	if kind == KindTimeout {
		code = http.StatusGatewayTimeout
	}
	st.outcome, st.errKind, st.errCode = telemetry.OutcomeUpstreamError, kind, code
	g.metrics.UpstreamErrors.WithLabelValues(st.route.Upstream.Name, string(kind)).Inc()
	writeUpstreamError(w, code, kind, st.requestID)
}

var errRequestTimeout = errors.New("upstream request timeout")

func classifyTransportError(err error, ctx context.Context) UpstreamErrorKind {
	if errors.Is(context.Cause(ctx), errRequestTimeout) || errors.Is(err, context.DeadlineExceeded) {
		return KindTimeout
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return KindTimeout
	}
	var certErr *tls.CertificateVerificationError
	var unknownAuth x509.UnknownAuthorityError
	var hostErr x509.HostnameError
	var recErr tls.RecordHeaderError
	if errors.As(err, &certErr) || errors.As(err, &unknownAuth) || errors.As(err, &hostErr) ||
		errors.As(err, &recErr) || strings.Contains(err.Error(), "tls:") {
		return KindTLS
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Op == "dial" {
		return KindConnect
	}
	return KindProtocol
}

// ServeHTTP is the request pipeline (docs/architecture/03-data-plane.md §2,
// 12-traffic-management.md): validate → classify → body limit → circuit →
// rate limits → concurrency (route → workload → budgets → application, with
// bounded queueing) → proxy.
func (g *Gateway) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	st := &reqState{start: time.Now()}
	w := &statusWriter{ResponseWriter: rw}

	st.requestID = r.Header.Get(g.cfg.RequestID.Header)
	if !g.cfg.RequestID.TrustIncoming || !validRequestID(st.requestID) {
		st.requestID = newRequestID()
	}
	// The response ID header is set on gateway-generated responses (reject,
	// proxyError) and on upstream responses (ModifyResponse); setting it here
	// as well would duplicate it, because the proxy adds upstream headers.

	st.sn = g.active.Load()
	if st.sn == nil {
		// Cold start without any configuration: fail closed (ADR-0010).
		st.route = unconfiguredRoute
		g.to(st, stClassified)
		g.metrics.Incoming.WithLabelValues(st.route.Name).Inc()
		g.reject(w, r, st, ReasonNotConfigured, 5*time.Second)
		return
	}
	st.route = st.sn.classifier.classify(r)
	g.to(st, stClassified)
	route := st.route
	wl := route.Workload
	up := route.Upstream
	g.metrics.Incoming.WithLabelValues(route.Name).Inc()

	if reason := g.validate(r); reason != "" {
		g.reject(w, r, st, reason, 0)
		return
	}
	if route.noRoute {
		g.reject(w, r, st, ReasonNoRoute, 0)
		return
	}

	// Body size: reject declared oversize bodies before admission; enforce
	// the limit while streaming for chunked bodies.
	if r.ContentLength > route.MaxBody {
		g.reject(w, r, st, ReasonBodyTooLarge, 0)
		return
	}
	if r.Body != nil && r.Body != http.NoBody {
		r.Body = &limitedBody{rc: r.Body, remaining: route.MaxBody, st: st}
	}

	// Circuit breaker first: a request that will fail fast must not consume
	// rate-limit tokens or a queue slot.
	if up.Breaker != nil {
		t, ok, retry := up.Breaker.Allow()
		if !ok {
			g.reject(w, r, st, ReasonCircuitOpen, retry)
			return
		}
		st.ticket, st.breaker = t, up.Breaker
	}

	// Rate limits (global → application → route → workload → client) before
	// concurrency, so rate-limited traffic never occupies a slot or a queue
	// position. Tokens taken by earlier buckets are refunded when a later one
	// rejects, so one bucket's rejections do not drain another's budget.
	buckets := [4]*admission.TokenBucket{g.globalBucket, up.Bucket, route.Bucket, wl.Bucket}
	for i, b := range buckets {
		if ok, wait := b.Allow(); !ok {
			for j := 0; j < i; j++ {
				buckets[j].Refund()
			}
			g.reject(w, r, st, ReasonRateLimited, wait)
			return
		}
	}
	if wl.Clients != nil {
		if ok, wait := wl.Clients.Allow(g.clientKey(r)); !ok {
			for _, b := range buckets {
				b.Refund()
			}
			g.reject(w, r, st, ReasonClientRateLimited, wait)
			return
		}
	}

	// Request deadline: queue wait and upstream time together.
	timeout := up.RequestTimeout
	st.longLived = wl.LongLived || r.Header.Get("Upgrade") != ""
	if st.longLived {
		timeout = wl.MaxStream
	} else if wl.Deadline > 0 && wl.Deadline < timeout {
		timeout = wl.Deadline
	}
	ctx, cancel := context.WithTimeoutCause(context.WithValue(r.Context(), ctxKey{}, st), timeout, errRequestTimeout)
	defer cancel()

	var permit *admission.Permit
	if st.longLived {
		// Long-lived connections hold a stream slot, not a concurrency
		// permit: they would pin adaptive limits and distort latency samples.
		streams := wl.Streams
		if streams == nil {
			streams = g.streams
		}
		p, _ := admission.AcquireAll(streams)
		if p == nil {
			g.reject(w, r, st, ReasonStreamLimit, time.Second)
			return
		}
		permit = p
	} else {
		p, full, queued, err := g.sched.Admit(ctx, wl.Queue, claims(route), up.Name)
		if queued {
			g.to(st, stQueued)
		}
		if err != nil {
			g.admitFailed(w, r, st, err, full)
			return
		}
		permit = p
		g.sampleScopes(st, route)
	}
	g.to(st, stAdmitted)
	g.metrics.Admitted.WithLabelValues(route.Name, up.Name).Inc()

	defer func() {
		// Runs on completion, cancellation, upstream failure and on the
		// http.ErrAbortHandler panic the reverse proxy raises when a response
		// body copy fails mid-stream. The permit is always released, and the
		// breaker always learns the outcome of the request it admitted.
		cancel()
		p := recover()
		if p != nil && st.outcome == "" {
			if r.Context().Err() != nil {
				st.outcome, st.errCode = telemetry.OutcomeClientCancelled, 499
			} else {
				st.outcome, st.errKind = telemetry.OutcomeUpstreamError, KindAborted
				g.metrics.UpstreamErrors.WithLabelValues(up.Name, string(KindAborted)).Inc()
			}
		}
		permit.Release()
		g.finish(r, st, w.status)
		if p != nil {
			panic(p)
		}
	}()
	up.proxy.ServeHTTP(w, r.WithContext(ctx))
}

// admitFailed answers a request that could not be admitted.
func (g *Gateway) admitFailed(w *statusWriter, r *http.Request, st *reqState, err error, full *admission.Limiter) {
	switch {
	case errors.Is(err, queue.ErrNoWait):
		// Demand evidence for the scope that was full; never an upstream signal.
		if c := st.sn.byLimiter[full]; c != nil {
			c.OnReject()
		}
		g.reject(w, r, st, ReasonConcurrencyLimit, time.Second)
	case errors.Is(err, queue.ErrQueueFull):
		g.reject(w, r, st, ReasonQueueFull, time.Second)
	case errors.Is(err, queue.ErrQueueTimeout):
		g.reject(w, r, st, ReasonQueueTimeout, time.Second)
	case errors.Is(err, errCircuitOpen):
		g.reject(w, r, st, ReasonCircuitOpen, time.Second)
	case errors.Is(err, errShuttingDown):
		g.reject(w, r, st, ReasonShuttingDown, 0)
	case r.Context().Err() != nil: // client went away while waiting: nothing to send
		g.cancelled(r, st)
	default: // the request deadline expired while waiting
		g.reject(w, r, st, ReasonDeadlineExceeded, time.Second)
	}
}

var (
	errCircuitOpen  = errors.New("circuit open")
	errShuttingDown = errors.New("shutting down")
)

// sampleScopes records, at admission, which controlled scopes the request
// holds and their in-flight counts (the controller samples' load context).
func (g *Gateway) sampleScopes(st *reqState, rt *Route) {
	add := func(l *admission.Limiter, c *control.Controller) {
		if c != nil {
			st.scopes = append(st.scopes, scopeSample{c: c, inflight: l.InFlight()})
		}
	}
	add(rt.Limiter, rt.Controller)
	add(rt.Workload.Limiter, rt.Workload.Controller)
	for _, b := range rt.Workload.Budgets {
		add(b.B.Limiter, b.B.Controller)
	}
	add(rt.Upstream.Limiter, rt.Upstream.Controller)
}

// validate enforces protocol and anti-proxy rules. Returns "" when the request is acceptable.
func (g *Gateway) validate(r *http.Request) Reason {
	if r.Method == http.MethodConnect {
		return ReasonMethodNotAllowed
	}
	if !g.methods[r.Method] {
		return ReasonMethodNotAllowed
	}
	if r.RequestURI == "*" {
		return ReasonInvalidRequest
	}
	// Absolute-form request targets ("GET http://other/ HTTP/1.1") are proxy
	// requests. The destination never comes from the request, but such
	// requests are refused so the gateway can't be mistaken for an open proxy.
	if !strings.HasPrefix(r.RequestURI, "/") {
		return ReasonProxyRequestDenied
	}
	if len(g.allowedHosts) > 0 {
		host := r.Host
		if h, _, err := net.SplitHostPort(host); err == nil {
			host = h
		}
		if !g.allowedHosts[strings.ToLower(host)] {
			return ReasonHostNotAllowed
		}
	}
	if !g.cfg.Server.AllowWebSocket && r.Header.Get("Upgrade") != "" {
		return ReasonUpgradeUnsupported
	}
	return ""
}

func (g *Gateway) reject(w *statusWriter, r *http.Request, st *reqState, reason Reason, retryAfter time.Duration) {
	if reason == ReasonMethodNotAllowed {
		w.Header().Set("Allow", g.allowHeader)
	}
	w.Header().Set(g.cfg.RequestID.Header, st.requestID)
	code := writeRejection(w, reason, retryAfter, st.requestID)
	st.outcome = telemetry.OutcomeRejected
	g.releaseTicket(st)
	switch reason {
	case ReasonQueueTimeout, ReasonDeadlineExceeded:
		g.to(st, stTimedOut)
	default:
		g.to(st, stRejected)
	}
	g.metrics.Rejections.WithLabelValues(st.route.Name, string(reason)).Inc()
	g.metrics.WorkloadRejections.WithLabelValues(st.route.Workload.Name, string(reason)).Inc()
	g.metrics.Completed.WithLabelValues(st.route.Name, telemetry.OutcomeRejected, telemetry.CodeClass(code)).Inc()
	g.metrics.Duration.WithLabelValues(st.route.Name, telemetry.OutcomeRejected).Observe(time.Since(st.start).Seconds())
	if g.rejectLog.allow() {
		g.log.LogAttrs(r.Context(), slog.LevelWarn, "request rejected",
			slog.String("request_id", st.requestID), slog.String("route", st.route.Name),
			slog.String("workload", st.route.Workload.Name),
			slog.String("reason", string(reason)), slog.Int("status", code),
			slog.String("method", r.Method), slog.String("path", r.URL.Path),
			slog.String("client_ip", g.trust.clientIP(r).String()))
	}
}

// cancelled ends a request whose client left before admission (no response).
func (g *Gateway) cancelled(r *http.Request, st *reqState) {
	st.outcome = telemetry.OutcomeClientCancelled
	g.releaseTicket(st)
	g.to(st, stCancelled)
	g.metrics.Completed.WithLabelValues(st.route.Name, telemetry.OutcomeClientCancelled, "499").Inc()
	g.metrics.Duration.WithLabelValues(st.route.Name, telemetry.OutcomeClientCancelled).Observe(time.Since(st.start).Seconds())
}

// releaseTicket gives back a breaker ticket that was not used to forward the
// request (a half-open trial slot must never be lost to a local rejection).
func (g *Gateway) releaseTicket(st *reqState) {
	if st.breaker != nil {
		st.breaker.Record(st.ticket, circuit.Ignore)
		st.breaker = nil
	}
}

// finish records metrics and the access log for forwarded requests.
func (g *Gateway) finish(r *http.Request, st *reqState, status int) {
	route := st.route
	if st.outcome == "" {
		switch {
		case status >= 500:
			st.outcome = telemetry.OutcomeUpstream5xx
			g.metrics.UpstreamErrors.WithLabelValues(route.Upstream.Name, string(KindHTTP5xx)).Inc()
		default:
			st.outcome = telemetry.OutcomeSuccess
		}
	}
	if st.errCode != 0 {
		status = st.errCode
	}
	end := time.Now()
	g.recordBreaker(st, status)
	switch {
	case st.outcome == telemetry.OutcomeSuccess || st.outcome == telemetry.OutcomeUpstream5xx:
		g.to(st, stCompleted)
	case st.outcome == telemetry.OutcomeClientCancelled:
		g.to(st, stCancelled)
	case st.outcome == telemetry.OutcomeRejected:
		g.to(st, stRejected)
	case st.errKind == KindTimeout:
		g.to(st, stTimedOut)
	default:
		g.to(st, stFailed)
	}
	if !st.longLived {
		g.feedControllers(st, end)
	}
	g.metrics.Completed.WithLabelValues(route.Name, st.outcome, telemetry.CodeClass(status)).Inc()
	g.metrics.Duration.WithLabelValues(route.Name, st.outcome).Observe(end.Sub(st.start).Seconds())
	if !st.dispatched.IsZero() {
		g.metrics.Overhead.WithLabelValues(route.Name).Observe(st.dispatched.Sub(st.start).Seconds())
		if !st.upstreamHeaders.IsZero() {
			g.metrics.UpstreamTime.WithLabelValues(route.Upstream.Name).Observe(st.upstreamHeaders.Sub(st.dispatched).Seconds())
		}
	}
	if !g.cfg.Logging.AccessLog || (g.cfg.Logging.AccessLogSampleRate < 1 && rand.Float64() >= g.cfg.Logging.AccessLogSampleRate) {
		return
	}
	attrs := []slog.Attr{
		slog.String("request_id", st.requestID), slog.String("method", r.Method),
		slog.String("path", r.URL.Path), slog.String("query", g.redactor.Query(r.URL.RawQuery)),
		slog.String("route", route.Name), slog.String("workload", route.Workload.Name),
		slog.String("upstream", route.Upstream.Name), slog.String("state", st.stage.String()),
		slog.Int("status", status), slog.String("outcome", st.outcome),
		slog.Float64("duration_ms", float64(end.Sub(st.start).Microseconds())/1000),
		slog.String("client_ip", g.trust.clientIP(r).String()),
	}
	if !st.upstreamHeaders.IsZero() {
		attrs = append(attrs, slog.Float64("upstream_ttfb_ms", float64(st.upstreamHeaders.Sub(st.dispatched).Microseconds())/1000))
	}
	if st.errKind != "" {
		attrs = append(attrs, slog.String("upstream_error", string(st.errKind)))
	}
	if g.cfg.Logging.LogHeaders {
		attrs = append(attrs, slog.Any("headers", g.redactor.Headers(r.Header)))
	}
	g.log.LogAttrs(r.Context(), slog.LevelInfo, "request", attrs...)
}

// feedControllers turns a forwarded request's outcome into controller samples.
// Latency is measured from dispatch to upstream response headers, so gateway
// time (and any future gateway queueing) is excluded. Gateway rejections
// never reach here; post-admission client errors are ignored.
func (g *Gateway) feedControllers(st *reqState, end time.Time) {
	s := control.Sample{Outcome: control.Ignored}
	switch st.outcome {
	case telemetry.OutcomeSuccess:
		s.Outcome = control.Success
	case telemetry.OutcomeUpstream5xx:
		s.Outcome = control.UpstreamError
	case telemetry.OutcomeUpstreamError:
		s.Outcome = control.UpstreamError
		if st.errKind == KindTimeout {
			s.Outcome = control.Timeout
		}
	}
	switch {
	case !st.dispatched.IsZero() && !st.upstreamHeaders.IsZero():
		s.RTT = st.upstreamHeaders.Sub(st.dispatched)
	case !st.dispatched.IsZero():
		s.RTT = end.Sub(st.dispatched)
	}
	for _, sc := range st.scopes {
		s.InFlight = sc.inflight
		sc.c.Record(s)
	}
}

// recordBreaker reports a forwarded request's outcome to the upstream's
// breaker. Only upstream failures count; the gateway's own rejections and
// client cancellations are not evidence about the upstream.
func (g *Gateway) recordBreaker(st *reqState, status int) {
	b := st.breaker
	if b == nil {
		return
	}
	st.breaker = nil
	o := circuit.Ignore
	switch st.outcome {
	case telemetry.OutcomeSuccess:
		o = circuit.Success
	case telemetry.OutcomeUpstream5xx:
		o = circuit.Success
		if st.route.Upstream.failStatus[status] {
			o = circuit.Failure
		}
	case telemetry.OutcomeUpstreamError:
		o = circuit.Failure
	}
	b.Record(st.ticket, o)
}

// logLimiter caps rejection log lines per second (a flood of rejections must
// not turn into a flood of log I/O).
type logLimiter struct{ b *admission.TokenBucket }

func (l logLimiter) allow() bool {
	if l.b == nil {
		return false
	}
	ok, _ := l.b.Allow()
	return ok
}
