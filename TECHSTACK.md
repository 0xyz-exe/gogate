# TECHSTACK

- Go 1.23+; standard library only. Static compilation, net/http, reverse proxy, JSON, synchronization, and testing need no third-party runtime dependencies.
- `net/http/httputil.ReverseProxy` preserves HTTP semantics while enabling safe header policy and transport limits.
- JSON configuration, strictly decoded and validated before listener startup.
- `sync/atomic` round-robin counters; mutex-protected health and token-bucket state.
- Prometheus text exposition implemented with standard library; no client library required.
- `go test`, `go test -race`, `go vet`, `gofmt`; GitHub Actions on Go 1.23 and current stable.
- Target: Windows, Linux, macOS. No database, frontend, container, or external service required.
