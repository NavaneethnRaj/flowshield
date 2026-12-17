package gateway

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"os"
	"sync"
	"syscall"
	"time"

	"flowshield/gateway/internal/admission"
	"flowshield/gateway/internal/circuit"
	"flowshield/gateway/internal/config"
	"flowshield/gateway/internal/control"
)

// Upstream is one configured destination with its own connection pool,
// concurrency limit and reverse proxy.
type Upstream struct {
	Name           string
	Target         *url.URL
	Limiter        *admission.Limiter
	Controller     *control.Controller
	RequestTimeout time.Duration
	PreserveHost   bool
	Bucket         *admission.TokenBucket // application-level rate limit
	Breaker        *circuit.Breaker       // nil when disabled
	failStatus     map[int]bool           // statuses the breaker counts as failures
	transport      *http.Transport
	proxy          *httputil.ReverseProxy
}

func buildTransport(u config.UpstreamConfig, maxLimit int, guard func(network, address string, c syscall.RawConn) error) (*http.Transport, error) {
	dialer := &net.Dialer{Timeout: u.DialTimeout, KeepAlive: 30 * time.Second, Control: guard}
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: u.TLS.ServerName}
	if u.TLS.CAFile != "" {
		pem, err := os.ReadFile(u.TLS.CAFile)
		if err != nil {
			return nil, fmt.Errorf("upstream %s: reading ca_file: %w", u.Name, err)
		}
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("upstream %s: ca_file contains no PEM certificates", u.Name)
		}
		tlsCfg.RootCAs = pool
	}
	// Only reachable in development mode (enforced by config validation).
	tlsCfg.InsecureSkipVerify = u.TLS.InsecureSkipVerify //nolint:gosec
	return &http.Transport{
		Proxy:                 nil, // never use HTTP(S)_PROXY from the environment
		DialContext:           dialer.DialContext,
		TLSClientConfig:       tlsCfg,
		TLSHandshakeTimeout:   u.TLSHandshakeTimeout,
		ResponseHeaderTimeout: u.ResponseHeaderTimeout,
		ExpectContinueTimeout: time.Second,
		IdleConnTimeout:       u.IdleConnTimeout,
		MaxIdleConns:          u.MaxIdleConnsPerHost,
		MaxIdleConnsPerHost:   u.MaxIdleConnsPerHost,
		// Concurrency is already bounded by admission; this is a second safety net.
		MaxConnsPerHost:    maxLimit + u.MaxIdleConnsPerHost,
		ForceAttemptHTTP2:  true,
		DisableCompression: true, // pass Content-Encoding through untouched
	}, nil
}

// instrumentedTransport measures dispatch time and time-to-response-headers.
type instrumentedTransport struct {
	base http.RoundTripper
	g    *Gateway
}

func (t instrumentedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	st := stateFrom(r.Context())
	if st != nil {
		st.dispatched = time.Now()
		t.g.to(st, stForwarded)
	}
	resp, err := t.base.RoundTrip(r)
	if st != nil {
		st.upstreamHeaders = time.Now()
	}
	return resp, err
}

var errBodyTooLarge = errors.New("request body exceeds limit")

// bufferPool recycles the reverse proxy's 32 KiB copy buffers; without it,
// every proxied response allocates a fresh buffer.
type bufferPool struct{ p sync.Pool }

func newBufferPool() *bufferPool {
	return &bufferPool{p: sync.Pool{New: func() any { b := make([]byte, 32<<10); return &b }}}
}

func (b *bufferPool) Get() []byte  { return *(b.p.Get().(*[]byte)) }
func (b *bufferPool) Put(x []byte) { b.p.Put(&x) }

var (
	linkLocal4 = netip.MustParsePrefix("169.254.0.0/16")
	linkLocal6 = netip.MustParsePrefix("fe80::/10")
)

// errDestinationBlocked: the resolved upstream address is forbidden.
var errDestinationBlocked = errors.New("upstream destination blocked by gateway security policy")

// dialGuard checks the address actually dialled, after DNS resolution.
// Configuration validation already refuses link-local IP literals; this
// closes the gap where an allowed host *name* resolves to a link-local
// (cloud metadata) address, whatever the configuration source.
func (g *Gateway) dialGuard() func(network, address string, c syscall.RawConn) error {
	if g.cfg.Security.AllowLinkLocalUpstreams {
		return nil
	}
	return func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil {
			return nil // not an IP:port (cannot happen for TCP dials)
		}
		ip := ap.Addr().Unmap()
		if linkLocal4.Contains(ip) || linkLocal6.Contains(ip) {
			return fmt.Errorf("%w: %s is link-local", errDestinationBlocked, ip)
		}
		return nil
	}
}
