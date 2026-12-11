package gateway

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func validConfig() Config {
	return Config{Listen: "127.0.0.1:0", RequestTimeout: Duration(time.Second), IdleTimeout: Duration(time.Second), DialTimeout: Duration(time.Second), Rate: 1, Burst: 2, MaxClients: 10, ClientIdleTTL: Duration(time.Minute), HealthInterval: Duration(time.Second), HealthTimeout: Duration(time.Second), Routes: []RouteConfig{{ID: "api", PathPrefix: "/", Upstreams: []string{"http://127.0.0.1:8081"}}}}
}
func TestConfigValidation(t *testing.T) {
	c := validConfig()
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	c.Routes[0].Upstreams = []string{"file:///tmp/x"}
	if err := c.Validate(); err == nil {
		t.Fatal("accepted non-http upstream")
	}
	c = validConfig()
	c.Routes = append(c.Routes, c.Routes[0])
	if err := c.Validate(); err == nil {
		t.Fatal("accepted duplicate route id")
	}
}
func TestLoadConfigRejectsUnknownAndTrailingJSON(t *testing.T) {
	for _, body := range []string{`{"oops":1}`, `{} {}`} {
		p := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(p, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadConfig(p); err == nil {
			t.Fatalf("accepted %s", body)
		}
	}
}
func TestLongestPrefixHostRoute(t *testing.T) {
	c := validConfig()
	c.Routes = append(c.Routes, RouteConfig{ID: "specific", Host: "example.test", PathPrefix: "/v1", Upstreams: []string{"http://127.0.0.1:8082"}})
	g, err := New(c, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := g.match("example.test", "/v1/users").cfg.ID; got != "specific" {
		t.Fatal(got)
	}
	if got := g.match("other.test", "/v1/users").cfg.ID; got != "api" {
		t.Fatal(got)
	}
}
func TestLimiterRefillAndBound(t *testing.T) {
	l := newLimiter(1, 1, 1, time.Second)
	now := time.Now()
	if !l.allow("a", now) || l.allow("a", now) {
		t.Fatal("bucket behavior")
	}
	if l.allow("b", now) {
		t.Fatal("state cap not enforced")
	}
	if !l.allow("b", now.Add(2*time.Second)) {
		t.Fatal("idle state was not evicted")
	}
}
func TestTrustedProxyClientIP(t *testing.T) {
	c := validConfig()
	c.TrustedProxies = []string{"127.0.0.0/8"}
	g, err := New(c, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", "http://gateway/", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("X-Forwarded-For", "198.51.100.24, 127.0.0.2")
	if got := g.clientIP(r).String(); got != "198.51.100.24" {
		t.Fatalf("client ip=%s", got)
	}
	r.RemoteAddr = "192.0.2.1:1234"
	if got := g.clientIP(r).String(); got != "192.0.2.1" {
		t.Fatalf("untrusted peer accepted forwarded address: %s", got)
	}
}

func TestRoundRobinAndUnhealthy(t *testing.T) {
	c := validConfig()
	c.Routes[0].Upstreams = append(c.Routes[0].Upstreams, "http://127.0.0.1:8082")
	g, err := New(c, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := g.routes[0]
	a, b := r.choose(), r.choose()
	if a == b {
		t.Fatal("round robin did not distribute")
	}
	a.healthy.Store(false)
	for i := 0; i < 5; i++ {
		if r.choose() == a {
			t.Fatal("selected unhealthy upstream")
		}
	}
	b.healthy.Store(false)
	if r.choose() != nil {
		t.Fatal("selected when all unhealthy")
	}
}
