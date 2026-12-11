# Style Guide

- Use standard-library packages; keep packages cohesive and avoid global mutable state.
- Format all Go with `gofmt`; idiomatic names, short functions, contextual errors.
- Validate untrusted configuration at startup; never silently substitute invalid values.
- Bound network operations with contexts/timeouts; make goroutine ownership and shutdown explicit.
- Synchronize shared state; add race-safe tests for concurrent paths.
- Log structured fields only: request ID, route ID, upstream URL host, status, duration. Never body/header values or credentials.
- Tests use local `httptest` servers, deterministic clocks where needed, no public network.
- Keep docs/examples synchronized with shipped behavior; mark omitted features explicitly.
