# GoGate

GoGate is a small Go reverse proxy/API gateway with host and path-prefix routing, round-robin upstream selection, active health checks, per-IP token-bucket rate limiting, and graceful shutdown. Standard library only; no dashboard or external services.

> GoGate is an advanced local/demo project, not a hardened production gateway. Review [SECURITY.md](SECURITY.md) and known limits before deployment.

## Prerequisites

- Go 1.23 or newer
- Git (optional)

## Run the demo

Clone the repository, then open three terminals from its root:

```sh
go run ./examples/demo -listen 127.0.0.1:8091 -name demo-a
```

```sh
go run ./examples/demo -listen 127.0.0.1:8092 -name demo-b
```

```sh
go run ./cmd/gogate -config config.example.json
```

The sample binds to loopback only. Send requests:

```sh
curl -i 'http://127.0.0.1:8080/api/hello?name=GoGate'
curl -i http://127.0.0.1:8080/healthz
curl -i http://127.0.0.1:8080/readyz
curl -i http://127.0.0.1:8080/metrics
```

Repeat the first command: responses alternate `upstream=demo-b` and `upstream=demo-a` (the pool's round-robin sequence begins at index 1). Stop one demo server; active health checks remove it from selection and restore it when healthy. Rate defaults are 5 requests/second with burst 10 per client IP. To observe 429, send a burst:

```sh
seq 1 40 | xargs -n1 -P40 sh -c 'curl -s -o /dev/null -w "%{http_code} " http://127.0.0.1:8080/api/test'
```

Windows PowerShell alternative:

```powershell
1..20 | ForEach-Object { (Invoke-WebRequest -SkipHttpErrorCheck http://127.0.0.1:8080/api/test).StatusCode }
```

## Configuration

Copy `config.example.json` to `config.json` (ignored by Git). Durations are Go duration strings (`"3s"`, `"1m"`). Unknown keys, malformed JSON, invalid CIDRs, invalid routes and non-HTTP(S) upstreams stop startup with an error. Required settings have no implicit defaults; see the sample.

- `listen`: gateway bind address. Sample binds loopback; choose interfaces deliberately.
- `request_timeout`, `idle_timeout`, `dial_timeout`: bounded HTTP handling and upstream transport.
- `rate_per_second`, `burst`, `max_clients`, `client_idle_ttl`: in-memory token bucket and bounded per-IP state.
- `health_interval`, `health_timeout`: active probe cadence and per-probe timeout.
- `trusted_proxies`: explicit proxy CIDRs allowed to supply `X-Forwarded-For`; empty means ignore client-supplied forwarded IP.
- `routes`: unique `id`, optional exact `host`, `path_prefix`, optional upstream `health_path`, ordered upstream URL list.

Route match uses exact host (if set) and the longest matching path prefix. Upstream order determines round-robin sequence. Only healthy upstreams are selected; all unhealthy returns 503. The health probe accepts 2xx/3xx. No retries: requests are never replayed.

## Architecture and request flow

`cmd/gogate` loads and validates JSON before binding. `internal/gateway` handles health/metrics endpoints, routing, client identity, token bucket, selection and `httputil.ReverseProxy`. Request IDs are validated if supplied, otherwise generated; forwarded identity headers are overwritten, and XFF trust is CIDR-gated. Upstream responses preserve status/body; request headers and query/body are forwarded. Logs include request ID, route, upstream host, status, duration only—not request bodies or arbitrary headers. `/metrics` exposes basic Prometheus text counters and per-route/upstream health state; `/readyz` reports whether every route has a healthy upstream.

## Tests and checks

```sh
gofmt -w $(git ls-files '*.go')
go test ./...
go test -race ./...   # requires CGO and a C compiler locally
go vet ./...
go build ./...
```

Tests use local `httptest` servers. CI runs tests, race detection (Linux), vet and build on Ubuntu, Windows and macOS.

## Known limits

Single process; in-memory health and limiter state; round-robin only; no TLS termination, authentication, distributed limiting, hot reload, circuit breaker, retries or administrative API. Metrics are unauthenticated—keep the listener on trusted networks. Health checks use the configured upstream health path (or `/`). Prefix matching is literal. No TLS client configuration/custom CA support.

## Security

See [SECURITY.md](SECURITY.md). Bind loopback for local use. Put GoGate behind a trusted TLS/auth ingress for real deployments, configure proxy CIDRs narrowly, and protect config files. This repository does not claim a security audit.

## Contributing

Open an issue or pull request with a focused change, regression test and updated documentation. Run formatting, `go test ./...`, `go vet ./...` and `go build ./...` before submitting. Do not submit credentials, production traffic data or real secrets.

## Repository Details

| Field | Value |
|---|---|
| Name | GoGate |
| Description | Go reverse proxy and API gateway with routing, health checks, load balancing and rate limiting |
| Repository | [github.com/0xyz-exe/gogate](https://github.com/0xyz-exe/gogate) |
| Visibility | Public (requested; repository creation/push status reported separately) |
| Primary language | Go |
| Technology | Go standard library, `net/http`, `httputil.ReverseProxy`, JSON |
| Implemented features | Host/path-prefix routing, round-robin, active health checks, token-bucket limiting, metrics, graceful shutdown |
| Tests | Local `go test ./...`, `go vet ./...`, `go build ./...`, `go mod verify` passed. GitHub Actions CI passed on Ubuntu, Windows and macOS at commit `85b867b`; Ubuntu `go test -race ./...` passed. Subsequent screenshot/docs commit requires fresh CI. |
| License | No license file added; default copyright applies |
| Contributions | Issues and pull requests; see above |

## Project Screenshot

![GoGate running locally with two upstreams, alternating responses, and health checks](docs/images/gogate-demo.png)

The screenshot shows the local gateway health/readiness responses and round-robin forwarding to both demo upstreams. No credentials or personal data are shown.

To reproduce the actual screenshot state, start both demo upstreams and the gateway using the commands above, then run:

```sh
curl -i http://127.0.0.1:8080/healthz
curl -i http://127.0.0.1:8080/readyz
curl -s http://127.0.0.1:8080/api/demo
curl -s http://127.0.0.1:8080/api/demo
```
