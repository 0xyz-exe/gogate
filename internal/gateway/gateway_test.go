package gateway

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }
func testGateway(t *testing.T, upstreams []string, rate float64, burst int) *Gateway {
	t.Helper()
	c := validConfig()
	c.Rate = rate
	c.Burst = burst
	c.Routes[0].Upstreams = upstreams
	g, err := New(c, quietLogger())
	if err != nil {
		t.Fatal(err)
	}
	return g
}
func TestProxyRoundRobinRequestAndHealth(t *testing.T) {
	var hits [2]atomic.Int32
	servers := make([]*httptest.Server, 2)
	for i := range servers {
		i := i
		servers[i] = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits[i].Add(1)
			fmt.Fprintf(w, "up%d %s?%s %s", i, r.URL.Path, r.URL.RawQuery, r.Header.Get("X-Test"))
		}))
	}
	defer servers[0].Close()
	defer servers[1].Close()
	g := testGateway(t, []string{servers[0].URL, servers[1].URL}, 100, 10)
	for _, want := range []string{"up0 /v1/items?a=1 yes", "up1 /v1/items?a=1 yes"} {
		req := httptest.NewRequest("POST", "http://gateway/v1/items?a=1", strings.NewReader("body"))
		req.Header.Set("X-Test", "yes")
		rec := httptest.NewRecorder()
		g.Handler().ServeHTTP(rec, req)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), want) {
			t.Fatalf("status=%d body=%q want=%q", rec.Code, rec.Body.String(), want)
		}
		if rec.Header().Get("X-Request-ID") == "" {
			t.Fatal("request ID missing")
		}
	}
	g.routes[0].upstreams[1].healthy.Store(false)
	rec := httptest.NewRecorder()
	g.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "http://gateway/v1", nil))
	if !strings.HasPrefix(rec.Body.String(), "up0") {
		t.Fatalf("unhealthy upstream selected: %s", rec.Body.String())
	}
	if hits[1].Load() != 1 {
		t.Fatalf("unhealthy hit count %d", hits[1].Load())
	}
}
func TestRateLimitAndHealthRoutes(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }))
	defer s.Close()
	g := testGateway(t, []string{s.URL}, 0.001, 1)
	for i, want := range []int{200, 429} {
		rec := httptest.NewRecorder()
		g.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "http://gateway/api", nil))
		if rec.Code != want {
			t.Fatalf("request %d status=%d want=%d", i, rec.Code, want)
		}
		if want == 429 && rec.Header().Get("Retry-After") == "" {
			t.Fatal("429 missing Retry-After")
		}
	}
	for _, p := range []string{"/healthz", "/readyz"} {
		rec := httptest.NewRecorder()
		g.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "http://gateway"+p, nil))
		if rec.Code != 200 {
			t.Fatalf("%s status %d", p, rec.Code)
		}
	}
}
func TestHealthCheckRecoversUpstream(t *testing.T) {
	var healthy atomic.Bool
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if healthy.Load() {
			w.WriteHeader(200)
		} else {
			w.WriteHeader(503)
		}
	}))
	defer s.Close()
	g := testGateway(t, []string{s.URL}, 100, 5)
	u := g.routes[0].upstreams[0]
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	g.checkRoute(ctx, g.routes[0])
	if u.healthy.Load() {
		t.Fatal("unhealthy endpoint remains healthy")
	}
	healthy.Store(true)
	g.checkRoute(ctx, g.routes[0])
	if !u.healthy.Load() {
		t.Fatal("healthy endpoint not restored")
	}
}
func TestConcurrentProxy(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	defer s.Close()
	g := testGateway(t, []string{s.URL}, 10000, 10000)
	done := make(chan struct{})
	for i := 0; i < 100; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			rec := httptest.NewRecorder()
			g.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "http://gateway/x", nil))
			if rec.Code != 204 {
				t.Errorf("status=%d", rec.Code)
			}
		}()
	}
	for i := 0; i < 100; i++ {
		<-done
	}
}
