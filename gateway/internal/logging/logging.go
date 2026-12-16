// Package logging provides the JSON logger and redaction helpers.
// Request and response bodies are never logged.
package logging

import (
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
)

const Redacted = "[REDACTED]"

func New(w io.Writer, level string) *slog.Logger {
	var lv slog.Level
	_ = lv.UnmarshalText([]byte(level))
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{Level: lv}))
}

// Redactor masks sensitive header values and query parameter values.
type Redactor struct {
	headers map[string]bool
	params  map[string]bool
}

func NewRedactor(headers, params []string) *Redactor {
	r := &Redactor{headers: map[string]bool{}, params: map[string]bool{}}
	for _, h := range headers {
		r.headers[http.CanonicalHeaderKey(h)] = true
	}
	for _, p := range params {
		r.params[strings.ToLower(p)] = true
	}
	return r
}

// Headers returns a copy safe for logging.
func (r *Redactor) Headers(h http.Header) map[string]string {
	out := make(map[string]string, len(h))
	for k, v := range h {
		if r.headers[http.CanonicalHeaderKey(k)] {
			out[k] = Redacted
		} else {
			out[k] = strings.Join(v, ", ")
		}
	}
	return out
}

// Query returns the raw query with sensitive parameter values replaced.
// Unparseable queries are dropped entirely.
func (r *Redactor) Query(raw string) string {
	if raw == "" {
		return ""
	}
	vals, err := url.ParseQuery(raw)
	if err != nil {
		return Redacted
	}
	for k := range vals {
		if r.params[strings.ToLower(k)] {
			for i := range vals[k] {
				vals[k][i] = Redacted
			}
		}
	}
	return vals.Encode()
}
