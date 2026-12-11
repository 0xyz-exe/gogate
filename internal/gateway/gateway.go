package gateway

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type Gateway struct {
	cfg                         Config
	routes                      []*route
	limiter                     *limiter
	trusted                     []*net.IPNet
	logger                      *slog.Logger
	transport                   *http.Transport
	reqCount, errCount, limited atomic.Uint64
	inFlight                    atomic.Int64
	healthLoops                 atomic.Int64
}
type route struct {
	cfg       RouteConfig
	upstreams []*upstream
	next      atomic.Uint64
}
type upstream struct {
	base    *url.URL
	healthy atomic.Bool
}

func New(c Config, logger *slog.Logger) (*Gateway, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if logger == nil {
		logger = slog.Default()
	}
	transport := &http.Transport{Proxy: http.ProxyFromEnvironment, DialContext: (&net.Dialer{Timeout: c.dialTimeout(), KeepAlive: 30 * time.Second}).DialContext, ForceAttemptHTTP2: true, IdleConnTimeout: c.idleTimeout(), ResponseHeaderTimeout: c.requestTimeout()}
	g := &Gateway{cfg: c, logger: logger, transport: transport, limiter: newLimiter(c.Rate, float64(c.Burst), c.MaxClients, c.clientIdleTTL())}
	for _, cidr := range c.TrustedProxies {
		_, n, _ := net.ParseCIDR(cidr)
		g.trusted = append(g.trusted, n)
	}
	for _, rc := range c.Routes {
		r := &route{cfg: rc}
		for _, raw := range rc.Upstreams {
			u, _ := url.Parse(raw)
			up := &upstream{base: u}
			up.healthy.Store(true)
			r.upstreams = append(r.upstreams, up)
		}
		g.routes = append(g.routes, r)
	}
	return g, nil
}
func (g *Gateway) Handler() http.Handler { return http.HandlerFunc(g.serve) }
func (g *Gateway) Ready() bool {
	for _, r := range g.routes {
		if r.choose() == nil {
			return false
		}
	}
	return true
}
func (g *Gateway) StartHealthChecks(ctx context.Context) {
	for _, r := range g.routes {
		r := r
		g.healthLoops.Add(1)
		go func() {
			defer g.healthLoops.Add(-1)
			ticker := time.NewTicker(g.cfg.healthInterval())
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					g.checkRoute(ctx, r)
				}
			}
		}()
	}
}
func (g *Gateway) checkRoute(ctx context.Context, r *route) {
	for _, u := range r.upstreams {
		c, cancel := context.WithTimeout(ctx, g.cfg.healthTimeout())
		path := r.cfg.HealthPath
		if path == "" {
			path = "/"
		}
		target := u.base.ResolveReference(&url.URL{Path: path})
		req, err := http.NewRequestWithContext(c, http.MethodGet, target.String(), nil)
		if err == nil {
			resp, e := http.DefaultClient.Do(req)
			if e == nil {
				resp.Body.Close()
				u.healthy.Store(resp.StatusCode >= 200 && resp.StatusCode < 400)
			} else {
				u.healthy.Store(false)
			}
		} else {
			u.healthy.Store(false)
		}
		cancel()
	}
}
func (r *route) choose() *upstream {
	n := len(r.upstreams)
	if n == 0 {
		return nil
	}
	start := r.next.Add(1) - 1
	for i := uint64(0); i < uint64(n); i++ {
		u := r.upstreams[(start+i)%uint64(n)]
		if u.healthy.Load() {
			return u
		}
	}
	return nil
}
func (g *Gateway) match(host, path string) *route {
	var found *route
	hostname := host
	if parsed, _, err := net.SplitHostPort(host); err == nil {
		hostname = parsed
	}
	for _, r := range g.routes {
		prefix := r.cfg.PathPrefix
		pathMatch := strings.HasPrefix(path, prefix) && (strings.HasSuffix(prefix, "/") || len(path) == len(prefix) || path[len(prefix)] == '/')
		if (r.cfg.Host == "" || strings.EqualFold(hostname, r.cfg.Host)) && pathMatch && (found == nil || len(prefix) > len(found.cfg.PathPrefix)) {
			found = r
		}
	}
	return found
}
func (g *Gateway) clientIP(r *http.Request) net.IP {
	ip := net.ParseIP(strings.Trim(r.RemoteAddr, "[]"))
	if h, _, e := net.SplitHostPort(r.RemoteAddr); e == nil {
		ip = net.ParseIP(h)
	}
	if ip == nil {
		return net.ParseIP("0.0.0.0")
	}
	trusted := false
	for _, n := range g.trusted {
		if n.Contains(ip) {
			trusted = true
			break
		}
	}
	if !trusted {
		return ip
	}
	chain := append([]string(nil), r.Header.Values("X-Forwarded-For")...)
	var parts []string
	for _, v := range chain {
		parts = append(parts, strings.Split(v, ",")...)
	}
	cur := ip
	for i := len(parts) - 1; i >= 0; i-- {
		candidate := net.ParseIP(strings.TrimSpace(parts[i]))
		if candidate == nil {
			break
		}
		cur = candidate
		isTrusted := false
		for _, n := range g.trusted {
			if n.Contains(cur) {
				isTrusted = true
				break
			}
		}
		if !isTrusted {
			break
		}
	}
	return cur
}
func requestID(r *http.Request) string {
	id := r.Header.Get("X-Request-ID")
	if len(id) >= 1 && len(id) <= 64 {
		valid := true
		for _, x := range id {
			if !(x >= 'a' && x <= 'z' || x >= 'A' && x <= 'Z' || x >= '0' && x <= '9' || x == '-' || x == '_') {
				valid = false
				break
			}
		}
		if valid {
			return id
		}
	}
	b := make([]byte, 16)
	if _, e := rand.Read(b); e != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(b)
}
func (g *Gateway) serve(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/healthz" {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
		return
	}
	if r.URL.Path == "/readyz" {
		if !g.Ready() {
			http.Error(w, "not ready", 503)
			return
		}
		w.WriteHeader(200)
		_, _ = w.Write([]byte("ready\n"))
		return
	}
	if r.URL.Path == "/metrics" {
		g.metrics(w)
		return
	}
	id := requestID(r)
	w.Header().Set("X-Request-ID", id)
	route := g.match(r.Host, r.URL.Path)
	if route == nil {
		http.NotFound(w, r)
		return
	}
	g.reqCount.Add(1)
	ip := g.clientIP(r)
	if !g.limiter.allow(ip.String(), time.Now()) {
		g.limited.Add(1)
		w.Header().Set("Retry-After", "1")
		http.Error(w, "rate limit exceeded", 429)
		return
	}
	up := route.choose()
	if up == nil {
		g.errCount.Add(1)
		http.Error(w, "upstream unavailable", 503)
		return
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), g.cfg.requestTimeout())
	defer cancel()
	r = r.WithContext(ctx)
	g.inFlight.Add(1)
	defer g.inFlight.Add(-1)
	proxy := httputil.NewSingleHostReverseProxy(up.base)
	proxy.Transport = g.transport
	proxy.FlushInterval = -1
	proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, err error) {
		g.errCount.Add(1)
		http.Error(w, "upstream unavailable", 502)
	}
	status := http.StatusBadGateway
	proxy.ModifyResponse = func(resp *http.Response) error {
		status = resp.StatusCode
		resp.Header.Set("X-Request-ID", id)
		return nil
	}
	proxy.Director = func(out *http.Request) {
		out.URL.Scheme = up.base.Scheme
		out.URL.Host = up.base.Host
		out.URL.Path = joinPath(up.base, out.URL)
		out.URL.RawPath = ""
		out.Host = up.base.Host
		out.Header.Set("X-Request-ID", id)
		out.Header.Set("X-Forwarded-Proto", g.scheme(r))
		out.Header.Set("X-Forwarded-For", ip.String())
		out.Header.Del("X-Real-IP")
		out.Header.Del("Forwarded")
	}
	proxy.ServeHTTP(w, r)
	g.logger.Info("request", "request_id", id, "route", route.cfg.ID, "upstream", up.base.Host, "status", status, "duration_ms", time.Since(start).Milliseconds())
}
func joinPath(base, req *url.URL) string {
	b := strings.TrimSuffix(base.Path, "/")
	p := req.Path
	if p == "" {
		p = "/"
	}
	return b + "/" + strings.TrimPrefix(p, "/")
}
func (g *Gateway) scheme(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		ip := net.ParseIP(peer)
		for _, cidr := range g.trusted {
			if ip != nil && cidr.Contains(ip) {
				if proto := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))); proto == "http" || proto == "https" {
					return proto
				}
				break
			}
		}
	}
	return "http"
}
func (g *Gateway) metrics(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	fmt.Fprintf(w, "gogate_requests_total %d\ngogate_upstream_errors_total %d\ngogate_rate_limited_total %d\ngogate_in_flight_requests %d\n", g.reqCount.Load(), g.errCount.Load(), g.limited.Load(), g.inFlight.Load())
	for _, r := range g.routes {
		for i, u := range r.upstreams {
			state := 0
			if u.healthy.Load() {
				state = 1
			}
			fmt.Fprintf(w, "gogate_upstream_healthy{route=%q,index=%q} %d\n", r.cfg.ID, strconv.Itoa(i), state)
		}
	}
}
func (g *Gateway) SweepLimiter(now time.Time) { g.limiter.sweep(now) }
func (g *Gateway) Routes() []string {
	out := make([]string, 0, len(g.routes))
	for _, r := range g.routes {
		out = append(out, r.cfg.ID)
	}
	sort.Strings(out)
	return out
}
