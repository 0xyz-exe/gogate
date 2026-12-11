package gateway

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strings"
	"time"
)

type Duration time.Duration

func (d *Duration) UnmarshalJSON(data []byte) error {
	var s string
	if len(data) > 0 && data[0] == '"' {
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		v, err := time.ParseDuration(s)
		if err != nil {
			return err
		}
		*d = Duration(v)
		return nil
	}
	var ns int64
	if err := json.Unmarshal(data, &ns); err != nil {
		return fmt.Errorf("duration must be a Go duration string or nanoseconds: %w", err)
	}
	*d = Duration(ns)
	return nil
}
func (d Duration) Value() time.Duration        { return time.Duration(d) }
func (c Config) requestTimeout() time.Duration { return c.RequestTimeout.Value() }
func (c Config) idleTimeout() time.Duration    { return c.IdleTimeout.Value() }
func (c Config) dialTimeout() time.Duration    { return c.DialTimeout.Value() }
func (c Config) clientIdleTTL() time.Duration  { return c.ClientIdleTTL.Value() }
func (c Config) healthInterval() time.Duration { return c.HealthInterval.Value() }
func (c Config) healthTimeout() time.Duration  { return c.HealthTimeout.Value() }

type Config struct {
	Listen         string        `json:"listen"`
	RequestTimeout Duration      `json:"request_timeout"`
	IdleTimeout    Duration      `json:"idle_timeout"`
	DialTimeout    Duration      `json:"dial_timeout"`
	Rate           float64       `json:"rate_per_second"`
	Burst          int           `json:"burst"`
	MaxClients     int           `json:"max_clients"`
	ClientIdleTTL  Duration      `json:"client_idle_ttl"`
	HealthInterval Duration      `json:"health_interval"`
	HealthTimeout  Duration      `json:"health_timeout"`
	TrustedProxies []string      `json:"trusted_proxies"`
	Routes         []RouteConfig `json:"routes"`
}

type RouteConfig struct {
	ID         string   `json:"id"`
	Host       string   `json:"host,omitempty"`
	PathPrefix string   `json:"path_prefix"`
	HealthPath string   `json:"health_path,omitempty"`
	Upstreams  []string `json:"upstreams"`
}

func LoadConfig(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, err
	}
	defer f.Close()
	var c Config
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	if err := d.Decode(&c); err != nil {
		return c, fmt.Errorf("decode config: %w", err)
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return c, fmt.Errorf("config must contain exactly one JSON value")
	}
	if err := c.Validate(); err != nil {
		return c, err
	}
	return c, nil
}

func (c Config) Validate() error {
	if c.Listen == "" {
		return fmt.Errorf("listen is required")
	}
	for name, d := range map[string]time.Duration{"request_timeout": c.requestTimeout(), "idle_timeout": c.idleTimeout(), "dial_timeout": c.dialTimeout(), "client_idle_ttl": c.clientIdleTTL(), "health_interval": c.healthInterval(), "health_timeout": c.healthTimeout()} {
		if d <= 0 {
			return fmt.Errorf("%s must be positive", name)
		}
	}
	if c.Rate <= 0 || c.Burst <= 0 || c.MaxClients <= 0 {
		return fmt.Errorf("rate_per_second, burst, max_clients must be positive")
	}
	for _, s := range c.TrustedProxies {
		if _, _, err := net.ParseCIDR(s); err != nil {
			return fmt.Errorf("trusted_proxies %q: %w", s, err)
		}
	}
	if len(c.Routes) == 0 {
		return fmt.Errorf("at least one route is required")
	}
	ids := map[string]bool{}
	for _, r := range c.Routes {
		if r.ID == "" || ids[r.ID] {
			return fmt.Errorf("route IDs must be non-empty and unique: %q", r.ID)
		}
		ids[r.ID] = true
		if !strings.HasPrefix(r.PathPrefix, "/") || strings.ContainsAny(r.PathPrefix, "?#") {
			return fmt.Errorf("route %q: path_prefix must start with / and contain no query or fragment", r.ID)
		}
		if r.HealthPath != "" && (!strings.HasPrefix(r.HealthPath, "/") || strings.ContainsAny(r.HealthPath, "?#")) {
			return fmt.Errorf("route %q: health_path must be an absolute path", r.ID)
		}
		if len(r.Upstreams) == 0 {
			return fmt.Errorf("route %q: at least one upstream required", r.ID)
		}
		seen := map[string]bool{}
		for _, raw := range r.Upstreams {
			u, err := url.Parse(raw)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
				return fmt.Errorf("route %q: invalid upstream URL %q", r.ID, raw)
			}
			if seen[raw] {
				return fmt.Errorf("route %q: duplicate upstream %q", r.ID, raw)
			}
			seen[raw] = true
		}
	}
	return nil
}
