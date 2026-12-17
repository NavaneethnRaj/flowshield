package gateway

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"flowshield/gateway/internal/config"
)

// Benchmarks compare the same loopback request sent directly to an upstream and
// through the gateway. The difference is the gateway's added cost per request
// (proxying, admission, telemetry) on this machine. Run:
//
//	go test -run '^$' -bench . -benchmem ./internal/gateway/
func benchUpstream(b *testing.B) *httptest.Server {
	payload := make([]byte, 1024)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(payload) }))
	b.Cleanup(srv.Close)
	return srv
}

func benchClient() *http.Client {
	return &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 512, MaxIdleConns: 512}}
}

func runParallel(b *testing.B, url string) {
	client := benchClient()
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			resp, err := client.Get(url)
			if err != nil {
				b.Fatal(err)
			}
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode != 200 {
				b.Fatalf("status %d", resp.StatusCode)
			}
		}
	})
}

func startBenchGW(b *testing.B, upstream string) string {
	cfg, err := config.Load([]string{"FLOWSHIELD_UPSTREAM_URL=" + upstream, "FLOWSHIELD_LISTEN=127.0.0.1:0",
		"FLOWSHIELD_ADMIN_LISTEN=127.0.0.1:0", "FLOWSHIELD_MAX_CONCURRENCY=10000", "FLOWSHIELD_ACCESS_LOG=false"})
	if err != nil {
		b.Fatal(err)
	}
	g, err := New(cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)), "bench")
	if err != nil {
		b.Fatal(err)
	}
	if err := g.Start(); err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = g.Shutdown(b.Context()) })
	return "http://" + g.ProxyAddr() + "/bench?x=1"
}

func BenchmarkDirect(b *testing.B) {
	runParallel(b, benchUpstream(b).URL+"/bench?x=1")
}

func BenchmarkThroughGateway(b *testing.B) {
	runParallel(b, startBenchGW(b, benchUpstream(b).URL))
}

func BenchmarkClassifier(b *testing.B) {
	c := newClassifier([]*Route{{Name: "a", Prefix: "/api/a"}, {Name: "b", Prefix: "/api/bookings", Methods: []string{"POST"}},
		{Name: "c", Prefix: "/static/"}}, &Route{Name: "default", Prefix: "/"}, trust{})
	r := httptest.NewRequest(http.MethodPost, "/api/bookings/123?x=1", nil)
	b.ReportAllocs()
	for b.Loop() {
		_ = c.classify(r)
	}
}
