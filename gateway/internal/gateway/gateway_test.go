package gateway

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"flowshield/gateway/internal/config"
)

// ---- helpers -----------------------------------------------------------------

type testGW struct {
	*Gateway
	url      string
	adminURL string
	logs     *syncBuffer
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

func startGW(t *testing.T, upstream string, mutate func(*config.Config)) *testGW {
	t.Helper()
	cfg, err := config.Load([]string{"FLOWSHIELD_UPSTREAM_URL=" + upstream,
		"FLOWSHIELD_LISTEN=127.0.0.1:0", "FLOWSHIELD_ADMIN_LISTEN=127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	// Phase 2 tests assert fixed-limit semantics; adaptive tests override this.
	cfg.Limits.Concurrency = &config.ConcurrencyConfig{Algorithm: config.AlgorithmFixed}
	if mutate != nil {
		mutate(cfg)
		if err := cfg.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	logs := &syncBuffer{}
	g, err := New(cfg, slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})), "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = g.Shutdown(ctx)
	})
	return &testGW{Gateway: g, url: "http://" + g.ProxyAddr(), adminURL: "http://" + g.AdminAddr(), logs: logs}
}

func do(t *testing.T, req *http.Request) (*http.Response, string) {
	t.Helper()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	return resp, string(b)
}

func get(t *testing.T, url string) (*http.Response, string) {
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	return do(t, req)
}

func metricsText(t *testing.T, g *testGW) string {
	req, _ := http.NewRequest(http.MethodGet, g.adminURL+"/metrics", nil)
	if g.cfg.Admin.Token != "" {
		req.Header.Set("Authorization", "Bearer "+g.cfg.Admin.Token)
	}
	_, body := do(t, req)
	return body
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// echo upstream: reports what it received.
func echoUpstream(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		http.SetCookie(w, &http.Cookie{Name: "sess", Value: "abc"})
		w.Header().Set("X-Upstream", "yes")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"method": r.Method, "path": r.URL.Path, "raw_path": r.URL.RawPath, "query": r.URL.RawQuery,
			"host": r.Host, "headers": r.Header, "body": string(body), "proto": r.Proto,
		})
	}))
	t.Cleanup(srv.Close)
	return srv
}

type echoed struct {
	Method  string              `json:"method"`
	Path    string              `json:"path"`
	RawPath string              `json:"raw_path"`
	Query   string              `json:"query"`
	Host    string              `json:"host"`
	Headers map[string][]string `json:"headers"`
	Body    string              `json:"body"`
}

func parseEcho(t *testing.T, s string) echoed {
	var e echoed
	if err := json.Unmarshal([]byte(s), &e); err != nil {
		t.Fatalf("bad echo %q: %v", s, err)
	}
	return e
}

// ---- HTTP correctness -----------------------------------------------------------

func TestMethodsPathQueryBodyAndHeadersArePreserved(t *testing.T) {
	up := echoUpstream(t)
	g := startGW(t, up.URL, nil)
	for _, m := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
		req, _ := http.NewRequest(m, g.url+"/a/b%2Fc/d?x=1&y=%20z&x=2", strings.NewReader("payload-"+m))
		req.Header.Set("Authorization", "Bearer secret-token")
		req.Header.Add("Cookie", "a=1; b=2")
		req.Header.Set("X-Custom", "v")
		resp, body := do(t, req)
		if resp.StatusCode != 200 {
			t.Fatalf("%s: status %d", m, resp.StatusCode)
		}
		e := parseEcho(t, body)
		if e.Method != m || e.Path != "/a/b/c/d" || e.RawPath != "/a/b%2Fc/d" || e.Query != "x=1&y=%20z&x=2" {
			t.Fatalf("%s: request line not preserved: %+v", m, e)
		}
		if e.Body != "payload-"+m {
			t.Fatalf("%s: body not preserved: %q", m, e.Body)
		}
		if e.Headers["Authorization"][0] != "Bearer secret-token" || e.Headers["Cookie"][0] != "a=1; b=2" || e.Headers["X-Custom"][0] != "v" {
			t.Fatalf("%s: headers not preserved: %v", m, e.Headers)
		}
		if resp.Header.Get("X-Upstream") != "yes" || !strings.Contains(resp.Header.Get("Set-Cookie"), "sess=abc") {
			t.Fatalf("%s: response headers not preserved", m)
		}
	}
	// HEAD: no body, headers kept
	req, _ := http.NewRequest(http.MethodHead, g.url+"/h", nil)
	resp, body := do(t, req)
	if resp.StatusCode != 200 || body != "" || resp.Header.Get("X-Upstream") != "yes" {
		t.Fatalf("HEAD: %d %q", resp.StatusCode, body)
	}
}

func TestUpstreamStatusAndBodyPropagation(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var code int
		fmt.Sscanf(strings.TrimPrefix(r.URL.Path, "/"), "%d", &code)
		if code == 304 || code == 204 {
			w.WriteHeader(code)
			return
		}
		w.WriteHeader(code)
		fmt.Fprintf(w, "status=%d", code)
	}))
	defer up.Close()
	g := startGW(t, up.URL, nil)
	for _, code := range []int{200, 201, 204, 301, 304, 400, 401, 404, 409, 418, 429, 500, 502, 503, 504} {
		client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		resp, err := client.Get(fmt.Sprintf("%s/%d", g.url, code))
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != code {
			t.Fatalf("expected %d got %d", code, resp.StatusCode)
		}
		if code != 204 && code != 304 && string(b) != fmt.Sprintf("status=%d", code) {
			t.Fatalf("%d: body %q", code, b)
		}
		// Upstream errors pass through unchanged: never labelled as a gateway rejection.
		if resp.Header.Get(HeaderRejectReason) != "" || resp.Header.Get(HeaderUpstreamError) != "" {
			t.Fatalf("%d: passthrough response must not carry gateway headers", code)
		}
	}
	m := metricsText(t, g)
	if !strings.Contains(m, `flowshield_requests_completed_total{code="5xx",outcome="upstream_5xx",route="default"} 4`) {
		t.Fatalf("upstream 5xx not recorded as upstream_5xx:\n%s", grep(m, "completed_total"))
	}
	if strings.Contains(m, "flowshield_rejections_total{") {
		t.Fatal("no rejections expected")
	}
}

func grep(s, sub string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.Contains(l, sub) {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

func TestStreamingRequestAndResponse(t *testing.T) {
	release := make(chan struct{})
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/upload" {
			n, _ := io.Copy(io.Discard, r.Body)
			fmt.Fprintf(w, "%d", n)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(200)
		fmt.Fprint(w, "data: first\n\n")
		w.(http.Flusher).Flush()
		<-release
		fmt.Fprint(w, "data: second\n\n")
	}))
	defer up.Close()
	g := startGW(t, up.URL, nil)

	// Response streaming: the first event must arrive before the second is produced.
	resp, err := http.Get(g.url + "/events")
	if err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(resp.Body).ReadString('\n')
	if err != nil || line != "data: first\n" {
		t.Fatalf("first chunk not streamed: %q %v", line, err)
	}
	close(release)
	resp.Body.Close()

	// Request streaming: chunked upload of unknown length.
	pr, pw := io.Pipe()
	go func() {
		for i := 0; i < 100; i++ {
			pw.Write(bytes.Repeat([]byte("x"), 1000))
		}
		pw.Close()
	}()
	req, _ := http.NewRequest(http.MethodPost, g.url+"/upload", pr)
	r2, body := do(t, req)
	if r2.StatusCode != 200 || body != "100000" {
		t.Fatalf("chunked upload: %d %q", r2.StatusCode, body)
	}
}

func TestForwardedHeadersUntrustedPeer(t *testing.T) {
	up := echoUpstream(t)
	g := startGW(t, up.URL, nil)
	req, _ := http.NewRequest(http.MethodGet, g.url+"/", nil)
	req.Host = "public.example"
	req.Header.Set("X-Forwarded-For", "6.6.6.6")
	req.Header.Set("X-Forwarded-Host", "evil")
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("Forwarded", "for=6.6.6.6")
	req.Header.Set("X-Real-Ip", "6.6.6.6")
	req.Header.Set("Connection", "X-Hop")
	req.Header.Set("X-Hop", "drop-me")
	_, body := do(t, req)
	e := parseEcho(t, body)
	if got := e.Headers["X-Forwarded-For"]; len(got) != 1 || got[0] != "127.0.0.1" {
		t.Fatalf("spoofed XFF must be replaced, got %v", got)
	}
	if e.Headers["X-Forwarded-Host"][0] != "public.example" || e.Headers["X-Forwarded-Proto"][0] != "http" {
		t.Fatalf("forwarded host/proto wrong: %v", e.Headers)
	}
	if _, ok := e.Headers["Forwarded"]; ok {
		t.Fatal("Forwarded from untrusted peer must be removed")
	}
	if _, ok := e.Headers["X-Real-Ip"]; ok {
		t.Fatal("X-Real-Ip from untrusted peer must be removed")
	}
	if _, ok := e.Headers["X-Hop"]; ok {
		t.Fatal("hop-by-hop header named in Connection must be removed")
	}
	if e.Host == "public.example" {
		t.Fatal("Host must be rewritten to the upstream host unless preserve_host is set")
	}
}

func TestForwardedHeadersTrustedPeerAndPreserveHost(t *testing.T) {
	up := echoUpstream(t)
	g := startGW(t, up.URL, func(c *config.Config) {
		c.Security.TrustedProxies = []string{"127.0.0.0/8"}
		c.Upstreams[0].PreserveHost = true
	})
	req, _ := http.NewRequest(http.MethodGet, g.url+"/", nil)
	req.Host = "public.example"
	req.Header.Set("X-Forwarded-For", "203.0.113.7")
	req.Header.Set("X-Forwarded-Proto", "https")
	_, body := do(t, req)
	e := parseEcho(t, body)
	if e.Headers["X-Forwarded-For"][0] != "203.0.113.7, 127.0.0.1" || e.Headers["X-Forwarded-Proto"][0] != "https" {
		t.Fatalf("trusted chain not extended: %v", e.Headers)
	}
	if e.Host != "public.example" {
		t.Fatalf("preserve_host: got %q", e.Host)
	}
	r, _ := http.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "127.0.0.1:5555"
	r.Header.Set("X-Forwarded-For", "203.0.113.7, 10.0.0.1")
	if ip := g.trust.clientIP(r); ip.String() != "10.0.0.1" {
		t.Fatalf("client IP must be the rightmost untrusted hop, got %s", ip)
	}
}

func TestRequestIDGeneratedAndPropagated(t *testing.T) {
	up := echoUpstream(t)
	g := startGW(t, up.URL, nil)
	resp, body := get(t, g.url+"/")
	if n := len(resp.Header.Values("X-Request-Id")); n != 1 {
		t.Fatalf("exactly one X-Request-Id expected, got %d", n)
	}
	id := resp.Header.Get("X-Request-Id")
	if len(id) != 24 || parseEcho(t, body).Headers["X-Request-Id"][0] != id {
		t.Fatalf("generated id not propagated: %q", id)
	}
	req, _ := http.NewRequest(http.MethodGet, g.url+"/", nil)
	req.Header.Set("X-Request-Id", "client-id-123")
	resp, _ = do(t, req)
	if resp.Header.Get("X-Request-Id") != "client-id-123" {
		t.Fatal("valid incoming id must be kept")
	}
	req.Header.Set("X-Request-Id", "bad id <script>")
	resp, _ = do(t, req)
	if resp.Header.Get("X-Request-Id") == "bad id <script>" {
		t.Fatal("invalid incoming id must be replaced")
	}
}

// ---- unauthorized proxying, protocol rules ---------------------------------------

func rawRequest(t *testing.T, addr, raw string) string {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := io.WriteString(c, raw); err != nil {
		t.Fatal(err)
	}
	resp, _ := io.ReadAll(c)
	return string(resp)
}

func TestUnauthorizedProxyingIsRefused(t *testing.T) {
	var hits atomic.Int64
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer up.Close()
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("request reached a non-configured host")
	}))
	defer other.Close()
	g := startGW(t, up.URL, nil)
	addr := g.ProxyAddr()
	otherHost := strings.TrimPrefix(other.URL, "http://")

	cases := map[string]string{
		"absolute-form": "GET " + other.URL + "/x HTTP/1.1\r\nHost: " + otherHost + "\r\nConnection: close\r\n\r\n",
		"CONNECT":       "CONNECT " + otherHost + " HTTP/1.1\r\nHost: " + otherHost + "\r\nConnection: close\r\n\r\n",
		"TRACE":         "TRACE / HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n",
		"asterisk":      "OPTIONS * HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n",
	}
	want := map[string]string{"absolute-form": "400", "CONNECT": "405", "TRACE": "405", "asterisk": "400"}
	for name, raw := range cases {
		resp := rawRequest(t, addr, raw)
		if !strings.HasPrefix(resp, "HTTP/1.1 "+want[name]) {
			t.Fatalf("%s: expected %s, got %q", name, want[name], firstLine(resp))
		}
		if !strings.Contains(strings.ToLower(resp), strings.ToLower(HeaderRejectReason)) {
			t.Fatalf("%s: missing reject reason header", name)
		}
	}
	// A Host header naming another server still goes to the configured upstream.
	resp := rawRequest(t, addr, "GET /ok HTTP/1.1\r\nHost: "+otherHost+"\r\nConnection: close\r\n\r\n")
	if !strings.HasPrefix(resp, "HTTP/1.1 200") || hits.Load() != 1 {
		t.Fatalf("Host header must not select the destination: %q hits=%d", firstLine(resp), hits.Load())
	}
}

func counter(metrics, series string) float64 {
	for _, l := range strings.Split(metrics, "\n") {
		if v, ok := strings.CutPrefix(l, series+" "); ok {
			var f float64
			fmt.Sscan(v, &f)
			return f
		}
	}
	return 0
}

func firstLine(s string) string { l, _, _ := strings.Cut(s, "\r\n"); return l }

// Request smuggling exploits disagreement about message boundaries between two
// HTTP processors. The gateway must (a) reject ambiguous framing that it cannot
// resolve safely, and (b) for framing RFC 9112 lets an intermediary resolve,
// forward exactly the messages it parsed, so the upstream never disagrees.
func TestRequestSmugglingDefences(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen = append(seen, fmt.Sprintf("%s %s body=%q xa=%q cl=%q", r.Method, r.URL.Path, b, r.Header.Get("X-A"), r.Header.Get("Content-Length")))
		mu.Unlock()
	}))
	defer up.Close()
	g := startGW(t, up.URL, nil)
	reset := func() { mu.Lock(); seen = nil; mu.Unlock() }
	got := func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), seen...) }

	// (a) Rejected outright.
	for name, p := range map[string]string{
		"duplicate conflicting Content-Length": "POST / HTTP/1.1\r\nHost: x\r\nContent-Length: 4\r\nContent-Length: 40\r\n\r\nabcd",
		"unknown Transfer-Encoding":            "POST / HTTP/1.1\r\nHost: x\r\nTransfer-Encoding: xchunked\r\n\r\n0\r\n\r\n",
		"space before colon":                   "GET / HTTP/1.1\r\nHost: x\r\nContent-Length : 5\r\n\r\n",
	} {
		reset()
		resp := rawRequest(t, g.ProxyAddr(), p)
		if !strings.HasPrefix(resp, "HTTP/1.1 400") && !strings.HasPrefix(resp, "HTTP/1.1 501") {
			t.Errorf("%s: expected 400/501, got %q", name, firstLine(resp))
		}
		if n := len(got()); n != 0 {
			t.Errorf("%s: %d request(s) reached upstream", name, n)
		}
	}

	// Malformed chunked body: headers are valid, so the request is admitted and
	// streamed; the body error must be reported as a client error (400), never
	// as an upstream failure.
	resp := rawRequest(t, g.ProxyAddr(), "POST / HTTP/1.1\r\nHost: x\r\nTransfer-Encoding: chunked\r\nConnection: close\r\n\r\nzz\r\nabc\r\n0\r\n\r\n")
	if !strings.HasPrefix(resp, "HTTP/1.1 400") {
		t.Errorf("malformed chunked body: expected 400, got %q", firstLine(resp))
	}
	if m := metricsText(t, g); strings.Contains(m, "flowshield_upstream_errors_total{") ||
		!strings.Contains(m, `flowshield_rejections_total{reason="invalid_request",route="default"} 1`) {
		t.Errorf("malformed client body must be a rejection, not an upstream error:\n%s", grep(m, "errors_total"))
	}

	// (b) CL + TE: RFC 9112 §6.3 — Transfer-Encoding wins and Content-Length is
	// removed before forwarding. The gateway and the upstream must agree that
	// this is two requests: an empty chunked POST and a separate GET, which
	// itself passes through the full admission pipeline.
	reset()
	before := counter(metricsText(t, g), `flowshield_requests_incoming_total{route="default"}`)
	rawRequest(t, g.ProxyAddr(), "POST / HTTP/1.1\r\nHost: x\r\nContent-Length: 6\r\nTransfer-Encoding: chunked\r\n\r\n0\r\n\r\nGET /second HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n")
	waitFor(t, func() bool { return len(got()) == 2 })
	s := got()
	if s[0] != `POST / body="" xa="" cl=""` || !strings.HasPrefix(s[1], "GET /second ") {
		t.Fatalf("framing disagreement between gateway and upstream: %q", s)
	}
	if after := counter(metricsText(t, g), `flowshield_requests_incoming_total{route="default"}`); after-before != 2 {
		t.Fatal("second message must be an ordinary, admission-controlled request")
	}

	// (b) obs-fold: RFC 9112 §5.2 — unfolded to a single space before forwarding.
	reset()
	rawRequest(t, g.ProxyAddr(), "GET /fold HTTP/1.1\r\nHost: x\r\nX-A: a\r\n b\r\nConnection: close\r\n\r\n")
	waitFor(t, func() bool { return len(got()) == 1 })
	if s := got(); !strings.Contains(s[0], `xa="a b"`) {
		t.Fatalf("folded header not normalised: %q", s)
	}
}

func TestAllowedHosts(t *testing.T) {
	up := echoUpstream(t)
	g := startGW(t, up.URL, func(c *config.Config) { c.Security.AllowedHosts = []string{"shop.example"} })
	req, _ := http.NewRequest(http.MethodGet, g.url+"/", nil)
	req.Host = "evil.example"
	resp, _ := do(t, req)
	if resp.StatusCode != http.StatusMisdirectedRequest || resp.Header.Get(HeaderRejectReason) != "host_not_allowed" {
		t.Fatalf("got %d", resp.StatusCode)
	}
	req.Host = "shop.example:8080"
	if resp, _ := do(t, req); resp.StatusCode != 200 {
		t.Fatalf("allowed host rejected: %d", resp.StatusCode)
	}
}

func TestWebSocketUpgradeDisabledByDefault(t *testing.T) {
	up := echoUpstream(t)
	g := startGW(t, up.URL, nil)
	req, _ := http.NewRequest(http.MethodGet, g.url+"/ws", nil)
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	resp, _ := do(t, req)
	if resp.StatusCode != http.StatusNotImplemented || resp.Header.Get(HeaderRejectReason) != "upgrade_not_supported" {
		t.Fatalf("got %d", resp.StatusCode)
	}
}

func TestWebSocketUpgradeWhenEnabled(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") != "echo" {
			w.WriteHeader(400)
			return
		}
		conn, brw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			return
		}
		defer conn.Close()
		brw.WriteString("HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: echo\r\n\r\n")
		brw.Flush()
		line, _ := brw.ReadString('\n')
		brw.WriteString("echo:" + line)
		brw.Flush()
	}))
	defer up.Close()
	g := startGW(t, up.URL, func(c *config.Config) { c.Server.AllowWebSocket = true })
	c, err := net.Dial("tcp", g.ProxyAddr())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(3 * time.Second))
	io.WriteString(c, "GET /ws HTTP/1.1\r\nHost: x\r\nConnection: Upgrade\r\nUpgrade: echo\r\n\r\n")
	br := bufio.NewReader(c)
	status, _ := br.ReadString('\n')
	if !strings.Contains(status, "101") {
		t.Fatalf("expected 101, got %q", status)
	}
	for {
		l, _ := br.ReadString('\n')
		if l == "\r\n" {
			break
		}
	}
	io.WriteString(c, "hello\n")
	got, _ := br.ReadString('\n')
	if got != "echo:hello\n" {
		t.Fatalf("upgraded stream not relayed: %q", got)
	}
	// Phase 4: an upgraded connection is long-lived: it holds a stream slot,
	// not an (adaptive) concurrency permit.
	if n := g.streams.InFlight(); n != 1 {
		t.Fatalf("an upgraded connection holds a stream slot while open; streams=%d", n)
	}
	if n := g.snap().upstreams[0].Limiter.InFlight(); n != 0 {
		t.Fatalf("an upgraded connection must not hold a concurrency permit; inflight=%d", n)
	}
}

// ---- admission ---------------------------------------------------------------------

// blockingUpstream holds every request until released; reports peak concurrency.
type blockingUpstream struct {
	*httptest.Server
	release chan struct{}
	cur     atomic.Int64
	peak    atomic.Int64
	hits    atomic.Int64
}

func newBlockingUpstream(t *testing.T) *blockingUpstream {
	b := &blockingUpstream{release: make(chan struct{})}
	b.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.hits.Add(1)
		n := b.cur.Add(1)
		for {
			p := b.peak.Load()
			if n <= p || b.peak.CompareAndSwap(p, n) {
				break
			}
		}
		defer b.cur.Add(-1)
		select {
		case <-b.release:
		case <-r.Context().Done():
			return
		}
		w.Write([]byte("ok"))
	}))
	t.Cleanup(b.Server.Close)
	return b
}

func TestFixedConcurrencyLimitRejectsWith503AndRecovers(t *testing.T) {
	up := newBlockingUpstream(t)
	g := startGW(t, up.URL, func(c *config.Config) { c.Upstreams[0].MaxConcurrency = 3 })
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); get(t, g.url+"/") }()
	}
	waitFor(t, func() bool { return up.cur.Load() == 3 })
	resp, body := get(t, g.url+"/")
	if len(resp.Header.Values("X-Request-Id")) != 1 {
		t.Fatal("rejections must carry exactly one request ID")
	}
	if resp.StatusCode != 503 || resp.Header.Get(HeaderRejectReason) != "concurrency_limit" || resp.Header.Get("Retry-After") != "1" {
		t.Fatalf("expected 503 concurrency_limit, got %d %v", resp.StatusCode, resp.Header)
	}
	var j map[string]string
	if json.Unmarshal([]byte(body), &j) != nil || j["error"] != "concurrency_limit" || j["request_id"] == "" {
		t.Fatalf("machine-readable body expected, got %q", body)
	}
	close(up.release)
	wg.Wait()
	waitFor(t, func() bool { return g.snap().upstreams[0].Limiter.InFlight() == 0 })
	if resp, _ := get(t, g.url+"/"); resp.StatusCode != 200 {
		t.Fatal("capacity must be available again after completion")
	}
	m := metricsText(t, g)
	for _, want := range []string{
		`flowshield_rejections_total{reason="concurrency_limit",route="default"} 1`,
		`flowshield_requests_incoming_total{route="default"} 5`,
		`flowshield_requests_admitted_total{route="default",upstream="default"} 4`,
		`flowshield_inflight{scope="upstream:default"} 0`,
		`flowshield_concurrency_limit{algorithm="fixed",mode="protect",scope="upstream:default"} 3`,
	} {
		if !strings.Contains(m, want) {
			t.Errorf("missing metric %s", want)
		}
	}
	if strings.Contains(m, `flowshield_upstream_errors_total{`) {
		t.Error("gateway rejections must not be counted as upstream errors")
	}
}

func TestConcurrencyNeverExceededUnderStress(t *testing.T) {
	up := httptest.NewServer(nil)
	var cur, peak atomic.Int64
	up.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := cur.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(2 * time.Millisecond)
		cur.Add(-1)
	})
	defer up.Close()
	const limit = 10
	g := startGW(t, up.URL, func(c *config.Config) { c.Upstreams[0].MaxConcurrency = limit })
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 200}}
	var ok, rejected atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < 400; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := client.Get(g.url + "/")
			if err != nil {
				t.Error(err)
				return
			}
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			switch resp.StatusCode {
			case 200:
				ok.Add(1)
			case 503:
				rejected.Add(1)
			default:
				t.Errorf("unexpected status %d", resp.StatusCode)
			}
		}()
	}
	wg.Wait()
	if peak.Load() > limit {
		t.Fatalf("upstream saw %d concurrent requests, limit %d", peak.Load(), limit)
	}
	if ok.Load()+rejected.Load() != 400 || ok.Load() == 0 || rejected.Load() == 0 {
		t.Fatalf("ok=%d rejected=%d", ok.Load(), rejected.Load())
	}
	waitFor(t, func() bool { return g.snap().upstreams[0].Limiter.InFlight() == 0 })
}

func TestPerRouteConcurrencyLimit(t *testing.T) {
	up := newBlockingUpstream(t)
	g := startGW(t, up.URL, func(c *config.Config) {
		c.Routes = []config.RouteConfig{{Name: "writes", PathPrefix: "/api/bookings", Methods: []string{"POST"}, MaxConcurrency: 1}}
	})
	go func() {
		req, _ := http.NewRequest(http.MethodPost, g.url+"/api/bookings", strings.NewReader("{}"))
		http.DefaultClient.Do(req)
	}()
	waitFor(t, func() bool { return up.cur.Load() == 1 })
	req, _ := http.NewRequest(http.MethodPost, g.url+"/api/bookings/", strings.NewReader("{}"))
	if resp, _ := do(t, req); resp.StatusCode != 503 {
		t.Fatalf("route limit not enforced: %d", resp.StatusCode)
	}
	// Path tricks must not escape the route.
	req, _ = http.NewRequest(http.MethodPost, g.url+"/x/../api/bookings", strings.NewReader("{}"))
	if resp, _ := do(t, req); resp.StatusCode != 503 {
		t.Fatalf("dot-segment path bypassed route limit: %d", resp.StatusCode)
	}
	// GET on the same path is a different class (method filter) → default route.
	done := make(chan int, 1)
	go func() { r, _ := get(t, g.url+"/api/bookings"); done <- r.StatusCode }()
	waitFor(t, func() bool { return up.cur.Load() == 2 })
	close(up.release)
	if code := <-done; code != 200 {
		t.Fatalf("GET should use the default route, got %d", code)
	}
}

func TestRateLimitReturns429(t *testing.T) {
	up := echoUpstream(t)
	g := startGW(t, up.URL, func(c *config.Config) { c.Limits.RateLimit = config.RateLimitConfig{RPS: 1, Burst: 2} })
	codes := []int{}
	var last *http.Response
	for i := 0; i < 4; i++ {
		r, _ := get(t, g.url+"/")
		codes = append(codes, r.StatusCode)
		last = r
	}
	if fmt.Sprint(codes) != "[200 200 429 429]" {
		t.Fatalf("got %v", codes)
	}
	if last.Header.Get(HeaderRejectReason) != "rate_limited" || last.Header.Get("Retry-After") != "1" {
		t.Fatalf("bad 429 headers: %v", last.Header)
	}
}

// ---- permit release on every path --------------------------------------------------

func TestPermitReleasedOnClientCancellation(t *testing.T) {
	up := newBlockingUpstream(t)
	g := startGW(t, up.URL, nil)
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, g.url+"/", nil)
	go http.DefaultClient.Do(req)
	waitFor(t, func() bool { return up.cur.Load() == 1 && g.snap().upstreams[0].Limiter.InFlight() == 1 })
	cancel()
	waitFor(t, func() bool { return g.snap().upstreams[0].Limiter.InFlight() == 0 })
	waitFor(t, func() bool { return up.cur.Load() == 0 }) // cancellation propagated upstream
	waitFor(t, func() bool {
		return strings.Contains(metricsText(t, g), `flowshield_requests_completed_total{code="4xx",outcome="client_cancelled",route="default"} 1`)
	})
	if strings.Contains(metricsText(t, g), "flowshield_upstream_errors_total{") {
		t.Fatal("client cancellation is not an upstream error")
	}
}

func TestPermitReleasedOnUpstreamConnectionFailure(t *testing.T) {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	ln.Close() // nothing listens here
	g := startGW(t, "http://"+addr, nil)
	resp, _ := get(t, g.url+"/")
	if len(resp.Header.Values("X-Request-Id")) != 1 {
		t.Fatal("upstream errors must carry exactly one request ID")
	}
	if resp.StatusCode != 502 || resp.Header.Get(HeaderUpstreamError) != "upstream_connect" {
		t.Fatalf("expected 502 upstream_connect, got %d %v", resp.StatusCode, resp.Header)
	}
	if resp.Header.Get(HeaderRejectReason) != "" {
		t.Fatal("upstream failure must not be labelled as a rejection")
	}
	if g.snap().upstreams[0].Limiter.InFlight() != 0 {
		t.Fatal("permit leaked")
	}
	if !strings.Contains(metricsText(t, g), `flowshield_upstream_errors_total{kind="connect",upstream="default"} 1`) {
		t.Fatal("upstream error not recorded")
	}
}

func TestUpstreamTimeouts(t *testing.T) {
	up := newBlockingUpstream(t)
	defer close(up.release)
	g := startGW(t, up.URL, func(c *config.Config) { c.Upstreams[0].ResponseHeaderTimeout = 100 * time.Millisecond })
	start := time.Now()
	resp, _ := get(t, g.url+"/")
	if resp.StatusCode != 504 || resp.Header.Get(HeaderUpstreamError) != "upstream_timeout" {
		t.Fatalf("expected 504 upstream_timeout, got %d", resp.StatusCode)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("timeout not applied")
	}
	if g.snap().upstreams[0].Limiter.InFlight() != 0 {
		t.Fatal("permit leaked on timeout")
	}

	g2 := startGW(t, up.URL, func(c *config.Config) { c.Upstreams[0].RequestTimeout = 150 * time.Millisecond })
	resp, _ = get(t, g2.url+"/")
	if resp.StatusCode != 504 {
		t.Fatalf("request deadline: expected 504, got %d", resp.StatusCode)
	}
}

func TestPermitReleasedWhenUpstreamAbortsMidResponse(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1000")
		w.WriteHeader(200)
		w.Write([]byte("partial"))
		w.(http.Flusher).Flush()
		conn, _, _ := http.NewResponseController(w).Hijack()
		conn.Close()
	}))
	defer up.Close()
	g := startGW(t, up.URL, nil)
	resp, err := http.Get(g.url + "/")
	if err == nil {
		io.ReadAll(resp.Body)
		resp.Body.Close()
	}
	waitFor(t, func() bool { return g.snap().upstreams[0].Limiter.InFlight() == 0 })
	waitFor(t, func() bool {
		return strings.Contains(metricsText(t, g), `flowshield_upstream_errors_total{kind="response_aborted",upstream="default"} 1`)
	})
}

func TestNonIdempotentRequestIsNeverReplayed(t *testing.T) {
	var hits atomic.Int64
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		io.ReadAll(r.Body)
		conn, _, _ := http.NewResponseController(w).Hijack()
		conn.Close() // fail after receiving the request
	}))
	defer up.Close()
	g := startGW(t, up.URL, nil)
	for _, h := range []map[string]string{{}, {"Idempotency-Key": "k1"}} {
		hits.Store(0)
		req, _ := http.NewRequest(http.MethodPost, g.url+"/pay", strings.NewReader(`{"amount":10}`))
		for k, v := range h {
			req.Header.Set(k, v)
		}
		resp, _ := do(t, req)
		if resp.StatusCode != 502 {
			t.Fatalf("expected 502, got %d", resp.StatusCode)
		}
		if hits.Load() != 1 {
			t.Fatalf("POST %v delivered %d times; must never be replayed", h, hits.Load())
		}
	}
}

func TestBodySizeLimits(t *testing.T) {
	var hits atomic.Int64
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		io.Copy(io.Discard, r.Body)
	}))
	defer up.Close()
	g := startGW(t, up.URL, func(c *config.Config) { c.Limits.MaxRequestBodyBytes = 1000 })
	// Declared too large: rejected before admission, upstream untouched.
	req, _ := http.NewRequest(http.MethodPost, g.url+"/", bytes.NewReader(make([]byte, 1001)))
	resp, _ := do(t, req)
	if resp.StatusCode != 413 || resp.Header.Get(HeaderRejectReason) != "body_too_large" || hits.Load() != 0 {
		t.Fatalf("declared oversize: %d hits=%d", resp.StatusCode, hits.Load())
	}
	// Exactly at the limit is fine.
	req, _ = http.NewRequest(http.MethodPost, g.url+"/", bytes.NewReader(make([]byte, 1000)))
	if resp, _ := do(t, req); resp.StatusCode != 200 {
		t.Fatalf("at-limit body rejected: %d", resp.StatusCode)
	}
	// Chunked (unknown length) over the limit.
	pr, pw := io.Pipe()
	go func() { pw.Write(make([]byte, 5000)); pw.Close() }()
	req, _ = http.NewRequest(http.MethodPost, g.url+"/", pr)
	resp, _ = do(t, req)
	if resp.StatusCode != 413 {
		t.Fatalf("chunked oversize: expected 413, got %d", resp.StatusCode)
	}
	if g.snap().upstreams[0].Limiter.InFlight() != 0 {
		t.Fatal("permit leaked")
	}
	if strings.Contains(metricsText(t, g), "flowshield_upstream_errors_total{") {
		t.Fatal("body limit is a rejection, not an upstream error")
	}
}

// ---- connections, TLS, admin, shutdown --------------------------------------------

func TestMaxConnections(t *testing.T) {
	up := echoUpstream(t)
	g := startGW(t, up.URL, func(c *config.Config) { c.Server.MaxConnections = 2 })
	var conns []net.Conn
	for i := 0; i < 2; i++ {
		c, err := net.Dial("tcp", g.ProxyAddr())
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, c)
	}
	waitFor(t, func() bool { return strings.Contains(metricsText(t, g), "flowshield_connections_active 2") })
	c3, err := net.Dial("tcp", g.ProxyAddr())
	if err != nil {
		t.Fatal(err)
	}
	_ = c3.SetReadDeadline(time.Now().Add(2 * time.Second))
	io.WriteString(c3, "GET / HTTP/1.1\r\nHost: x\r\n\r\n")
	if _, err := c3.Read(make([]byte, 1)); err == nil {
		t.Fatal("third connection must be closed")
	}
	waitFor(t, func() bool { return strings.Contains(metricsText(t, g), "flowshield_connections_rejected_total 1") })
	for _, c := range conns {
		c.Close()
	}
	waitFor(t, func() bool {
		r, err := http.Get(g.url + "/")
		if err == nil {
			r.Body.Close()
		}
		return err == nil
	})
}

func writeCA(t *testing.T, srv *httptest.Server) string {
	p := filepath.Join(t.TempDir(), "ca.pem")
	b := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw})
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestHTTPSUpstreamVerification(t *testing.T) {
	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("secure")) }))
	defer up.Close()
	// Default: certificate from an unknown CA is rejected.
	g := startGW(t, up.URL, nil)
	resp, _ := get(t, g.url+"/")
	if resp.StatusCode != 502 || resp.Header.Get(HeaderUpstreamError) != "upstream_tls" {
		t.Fatalf("unverified upstream must fail: %d %s", resp.StatusCode, resp.Header.Get(HeaderUpstreamError))
	}
	// With the CA configured it works.
	ca := writeCA(t, up)
	g2 := startGW(t, up.URL, func(c *config.Config) { c.Upstreams[0].TLS.CAFile = ca })
	resp, body := get(t, g2.url+"/")
	if resp.StatusCode != 200 || body != "secure" {
		t.Fatalf("verified upstream failed: %d %q", resp.StatusCode, body)
	}
	// Wrong server name fails even with the right CA.
	g3 := startGW(t, up.URL, func(c *config.Config) {
		c.Upstreams[0].TLS.CAFile = ca
		c.Upstreams[0].TLS.ServerName = "not-the-cert-name"
	})
	if resp, _ := get(t, g3.url+"/"); resp.StatusCode != 502 {
		t.Fatalf("hostname mismatch must fail: %d", resp.StatusCode)
	}
}

func TestAdminEndpointsSeparateAndProtected(t *testing.T) {
	var upstreamPaths []string
	var mu sync.Mutex
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		upstreamPaths = append(upstreamPaths, r.URL.Path)
		mu.Unlock()
	}))
	defer up.Close()
	token := "0123456789abcdef0123456789"
	g := startGW(t, up.URL, func(c *config.Config) { c.Admin.Token = token })
	// The proxy port never serves management endpoints: they are proxied.
	get(t, g.url+"/metrics")
	get(t, g.url+"/status")
	mu.Lock()
	if fmt.Sprint(upstreamPaths) != "[/metrics /status]" {
		t.Fatalf("management paths must not be served on the proxy port: %v", upstreamPaths)
	}
	mu.Unlock()
	if r, _ := get(t, g.adminURL+"/livez"); r.StatusCode != 200 {
		t.Fatal("livez must be unauthenticated")
	}
	if r, _ := get(t, g.adminURL+"/metrics"); r.StatusCode != 401 {
		t.Fatalf("metrics without token: %d", r.StatusCode)
	}
	req, _ := http.NewRequest(http.MethodGet, g.adminURL+"/status", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	r, body := do(t, req)
	if r.StatusCode != 200 || !strings.Contains(body, `"config_hash"`) || strings.Contains(body, token) {
		t.Fatalf("status: %d %s", r.StatusCode, body)
	}
}

func TestLogsRedactSensitiveData(t *testing.T) {
	up := echoUpstream(t)
	g := startGW(t, up.URL, func(c *config.Config) { c.Logging.LogHeaders = true })
	req, _ := http.NewRequest(http.MethodPost, g.url+"/login?user=bob&password=hunter2&token=abc", strings.NewReader(`{"card":"4111111111111111"}`))
	req.Header.Set("Authorization", "Bearer very-secret")
	req.Header.Set("Cookie", "session=s3cr3t")
	do(t, req)
	waitFor(t, func() bool { return strings.Contains(g.logs.String(), `"msg":"request"`) })
	logs := g.logs.String()
	for _, secret := range []string{"hunter2", "very-secret", "s3cr3t", "4111111111111111", "token=abc"} {
		if strings.Contains(logs, secret) {
			t.Fatalf("log contains sensitive value %q:\n%s", secret, logs)
		}
	}
	if !strings.Contains(logs, "user=bob") || !strings.Contains(logs, "[REDACTED]") {
		t.Fatalf("expected redacted but useful log, got:\n%s", logs)
	}
}

func TestGracefulShutdownDrainsInFlight(t *testing.T) {
	up := newBlockingUpstream(t)
	g := startGW(t, up.URL, func(c *config.Config) { c.Server.ShutdownTimeout = 5 * time.Second })
	result := make(chan int, 1)
	go func() {
		r, err := http.Get(g.url + "/")
		if err != nil {
			result <- -1
			return
		}
		io.ReadAll(r.Body)
		r.Body.Close()
		result <- r.StatusCode
	}()
	waitFor(t, func() bool { return up.cur.Load() == 1 })
	done := make(chan error, 1)
	go func() { done <- g.Shutdown(context.Background()) }()
	waitFor(t, func() bool { r, err := http.Get(g.adminURL + "/readyz"); return err != nil || r.StatusCode == 503 })
	time.Sleep(50 * time.Millisecond)
	if _, err := net.DialTimeout("tcp", g.ProxyAddr(), 200*time.Millisecond); err == nil {
		t.Fatal("new connections must be refused during shutdown")
	}
	close(up.release)
	if code := <-result; code != 200 {
		t.Fatalf("in-flight request must complete during drain, got %d", code)
	}
	if err := <-done; err != nil {
		t.Fatalf("shutdown: %v", err)
	}
}
