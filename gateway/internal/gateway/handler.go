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
	"flowshield/gateway/internal/telemetry"
)

type ctxKey struct{}

// reqState travels with the request through the reverse proxy.
type reqState struct {
	start           time.Time
	dispatched      time.Time
	upstreamHeaders time.Time
	requestID       string
	route           *Route
	bodyTooLarge    atomic.Bool // written by the transport's body-writer goroutine
	clientBodyErr   atomic.Bool // the client's request body could not be read (malformed/aborted)
	// set by the error handler
	errKind UpstreamErrorKind
	errCode int
	outcome string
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
		Transport:     instrumentedTransport{base: u.transport},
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

// ServeHTTP is the request pipeline (docs/architecture/03-data-plane.md §2).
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

	st.route = g.classifier.classify(r)
	route := st.route
	g.metrics.Incoming.WithLabelValues(route.Name).Inc()

	if reason := g.validate(r); reason != "" {
		g.reject(w, r, st, reason, 0)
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

	// Rate limits run before concurrency admission, so that rate-limited
	// traffic never occupies a concurrency slot.
	for _, b := range []*admission.TokenBucket{route.Bucket, g.globalBucket} {
		if ok, wait := b.Allow(); !ok {
			g.reject(w, r, st, ReasonRateLimited, wait)
			return
		}
	}

	permit, full := admission.AcquireAll(route.Limiter, route.Upstream.Limiter)
	if full != nil {
		g.reject(w, r, st, ReasonConcurrencyLimit, time.Second)
		return
	}
	g.metrics.Admitted.WithLabelValues(route.Name, route.Upstream.Name).Inc()

	ctx, cancel := context.WithTimeoutCause(context.WithValue(r.Context(), ctxKey{}, st),
		route.Upstream.RequestTimeout, errRequestTimeout)
	defer func() {
		// Runs on completion, cancellation, upstream failure and on the
		// http.ErrAbortHandler panic the reverse proxy raises when a response
		// body copy fails mid-stream. The permit is always released.
		cancel()
		permit.Release()
		if p := recover(); p != nil {
			if st.outcome == "" {
				if r.Context().Err() != nil {
					st.outcome, st.errCode = telemetry.OutcomeClientCancelled, 499
				} else {
					st.outcome, st.errKind = telemetry.OutcomeUpstreamError, KindAborted
					g.metrics.UpstreamErrors.WithLabelValues(route.Upstream.Name, string(KindAborted)).Inc()
				}
			}
			g.finish(r, st, w.status)
			panic(p)
		}
		g.finish(r, st, w.status)
	}()
	route.Upstream.proxy.ServeHTTP(w, r.WithContext(ctx))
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
	g.metrics.Rejections.WithLabelValues(st.route.Name, string(reason)).Inc()
	g.metrics.Completed.WithLabelValues(st.route.Name, telemetry.OutcomeRejected, telemetry.CodeClass(code)).Inc()
	g.metrics.Duration.WithLabelValues(st.route.Name, telemetry.OutcomeRejected).Observe(time.Since(st.start).Seconds())
	if g.rejectLog.allow() {
		g.log.LogAttrs(r.Context(), slog.LevelWarn, "request rejected",
			slog.String("request_id", st.requestID), slog.String("route", st.route.Name),
			slog.String("reason", string(reason)), slog.Int("status", code),
			slog.String("method", r.Method), slog.String("path", r.URL.Path),
			slog.String("client_ip", g.trust.clientIP(r).String()))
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
		slog.String("route", route.Name), slog.String("upstream", route.Upstream.Name),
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
