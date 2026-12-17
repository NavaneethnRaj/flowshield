package gateway

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"
)

// Reason is a closed enumeration of machine-readable rejection reasons.
// Sent in the X-FlowShield-Reject-Reason header and the JSON body.
type Reason string

const (
	ReasonConcurrencyLimit   Reason = "concurrency_limit"
	ReasonRateLimited        Reason = "rate_limited"
	ReasonBodyTooLarge       Reason = "body_too_large"
	ReasonMethodNotAllowed   Reason = "method_not_allowed"
	ReasonInvalidRequest     Reason = "invalid_request"
	ReasonProxyRequestDenied Reason = "proxy_request_denied"
	ReasonHostNotAllowed     Reason = "host_not_allowed"
	ReasonUpgradeUnsupported Reason = "upgrade_not_supported"
	ReasonShuttingDown       Reason = "shutting_down"
	// Phase 4
	ReasonQueueFull         Reason = "queue_full"
	ReasonQueueTimeout      Reason = "queue_timeout"
	ReasonDeadlineExceeded  Reason = "deadline_exceeded"
	ReasonCircuitOpen       Reason = "circuit_open"
	ReasonClientRateLimited Reason = "client_rate_limited"
	ReasonStreamLimit       Reason = "stream_limit"
	// Phase 5
	ReasonNotConfigured Reason = "not_configured" // cold start without a valid configuration (fail closed)
	ReasonNoRoute       Reason = "no_route"       // no route matched and unmatched_route is "reject"
)

// UpstreamErrorKind is a closed enumeration for upstream failures.
type UpstreamErrorKind string

const (
	KindTimeout  UpstreamErrorKind = "timeout"
	KindConnect  UpstreamErrorKind = "connect"
	KindTLS      UpstreamErrorKind = "tls"
	KindProtocol UpstreamErrorKind = "protocol"
	KindAborted  UpstreamErrorKind = "response_aborted"
	KindHTTP5xx  UpstreamErrorKind = "http_5xx"
)

const (
	HeaderRejectReason  = "X-FlowShield-Reject-Reason"
	HeaderUpstreamError = "X-FlowShield-Error"
)

var reasonStatus = map[Reason]int{
	ReasonConcurrencyLimit:   http.StatusServiceUnavailable,
	ReasonRateLimited:        http.StatusTooManyRequests,
	ReasonBodyTooLarge:       http.StatusRequestEntityTooLarge,
	ReasonMethodNotAllowed:   http.StatusMethodNotAllowed,
	ReasonInvalidRequest:     http.StatusBadRequest,
	ReasonProxyRequestDenied: http.StatusBadRequest,
	ReasonHostNotAllowed:     http.StatusMisdirectedRequest,
	ReasonUpgradeUnsupported: http.StatusNotImplemented,
	ReasonShuttingDown:       http.StatusServiceUnavailable,
	ReasonQueueFull:          http.StatusServiceUnavailable,
	ReasonNotConfigured:      http.StatusServiceUnavailable,
	ReasonNoRoute:            http.StatusNotFound,
	ReasonQueueTimeout:       http.StatusServiceUnavailable,
	ReasonDeadlineExceeded:   http.StatusServiceUnavailable,
	ReasonCircuitOpen:        http.StatusServiceUnavailable,
	ReasonClientRateLimited:  http.StatusTooManyRequests,
	ReasonStreamLimit:        http.StatusServiceUnavailable,
}

// writeJSON writes a static-shape JSON body. No request data is reflected
// except the validated request ID.
func writeJSON(w http.ResponseWriter, status int, body map[string]string) {
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeRejection(w http.ResponseWriter, reason Reason, retryAfter time.Duration, requestID string) int {
	status := reasonStatus[reason]
	w.Header().Set(HeaderRejectReason, string(reason))
	if retryAfter > 0 {
		secs := int(retryAfter.Seconds())
		if time.Duration(secs)*time.Second < retryAfter {
			secs++
		}
		w.Header().Set("Retry-After", strconv.Itoa(secs))
	}
	writeJSON(w, status, map[string]string{"error": string(reason), "request_id": requestID})
	return status
}

func writeUpstreamError(w http.ResponseWriter, status int, kind UpstreamErrorKind, requestID string) {
	w.Header().Set(HeaderUpstreamError, "upstream_"+string(kind))
	writeJSON(w, status, map[string]string{"error": "upstream_" + string(kind), "request_id": requestID})
}
