# GoGate PRD

## Overview
GoGate is a single-process HTTP reverse proxy/API gateway for explicitly configured host and path-prefix routes. It forwards requests to round-robin upstream pools, uses active health checks, per-client token-bucket limits, readiness/liveness endpoints, and structured access logs. No dashboard or dynamic configuration.

## Requirements
- Match optional exact host and required path prefix; choose longest matching prefix.
- Preserve method, path, query, body and end-to-end headers through `httputil.ReverseProxy`.
- Set/propagate request IDs; sanitize forwarded client/protocol headers; trust X-Forwarded-For only from configured CIDRs.
- Validate configuration at startup; reject malformed routes, URLs, durations, limits and duplicate route IDs.
- Round-robin healthy upstreams under concurrency; active health checks recover previously unhealthy endpoints.
- Per-IP token bucket with bounded client-state count and idle eviction; 429 with Retry-After.
- Bounded upstream timeouts, graceful shutdown, cancellation; no automatic retries.
- `/healthz`, `/readyz`, `/metrics`; no sensitive diagnostics.

## Request flow
Health/metrics endpoints → request ID → route selection → client identity → rate limiter → healthy upstream selection → reverse proxy → status/duration metrics and structured log. No match returns 404; exhausted route returns 503.

## Architecture
Standard-library Go modules: strict JSON config loader/validator, immutable router, atomic round-robin balancer with synchronized health flags, bounded token-bucket limiter, reverse proxy transport, HTTP server/lifecycle. One JSON config file; no external dependencies or mutable global state.

## Configuration
See `config.example.json`. Bind address, request/idle/dial timeouts, rate/burst/state cap/idle TTL, trusted proxy CIDRs, health interval/timeout, route IDs, host, path prefix, health path and upstream URLs. Defaults are defined in example; invalid or missing required values fail startup. Upstream URLs must be HTTP(S); do not configure secrets in URLs.

## Nonfunctional
Small dependency surface, race-safe shared state, bounded memory and goroutines, graceful cancellation, no request-body/secret logging. Health checks use a bounded client and configured path.

## Limits
Single process, in-memory rate state and health state, round-robin only; no distributed rate limiting, TLS termination, dynamic reload, circuit breaker, sticky sessions, retries, or admin API. Forwarded client IP is trustworthy only behind explicitly configured proxy CIDRs.
