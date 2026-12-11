# Security Policy

## Scope and reporting
GoGate is a network-facing reverse proxy. Report vulnerabilities privately via GitHub Security Advisories for this repository. Do not include live credentials or private user data in public issues.

## Threats and controls
- **Open proxy / SSRF:** only configured upstreams are dialed; config URLs and route entries are validated at startup. Treat config edits as privileged operations. No runtime route administration.
- **Spoofed client IP:** ignore incoming forwarded IP unless the immediate peer belongs to an explicit trusted CIDR; parse trusted proxy chains from the right.
- **Header injection / identity spoofing:** generate or validate request IDs; strip hop-by-hop headers and overwrite proxy identity headers.
- **Resource exhaustion:** request and upstream timeouts, bounded limiter map, idle eviction, bounded health-check concurrency, body streaming, no retries.
- **Sensitive data exposure:** logs and metrics omit bodies, credentials, arbitrary header values, and client IP; metrics label sets stay bounded.
- **Shutdown leaks:** context cancellation stops health-check loops and gracefully drains HTTP requests.
- **Misconfiguration:** strict startup validation; bind to loopback in example; TLS is expected at a trusted ingress in production.

## Operational guidance
Keep config filesystem permissions restrictive; never put credentials in upstream URLs or committed config. Expose metrics only on a trusted interface or network policy. Configure trusted proxies narrowly. GoGate does not provide TLS termination, authentication, distributed rate limiting, or a hardened production deployment profile. Keep Go current and review CI dependency/security alerts. This is a policy and threat summary, not a third-party security audit.