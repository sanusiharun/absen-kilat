# Performance baseline — 2026-12-06

Recorded baseline for AF-07 (issue #177): a reproducible, stdlib-only load run
against the running API. A starting point, not a target or an SLO.

## Method

- Tool: `scripts/load_baseline.go` (Go stdlib; no external deps or infrastructure).
- Command: `go run scripts/load_baseline.go -target http://localhost:8090 -n 300 -c 10`
- Target: running `absen-api` (systemd, :8090), loopback from the same VPS.
- 300 requests per endpoint, 10 concurrent workers.

## Results (main `d462852`)

| Endpoint | Status | p50 | p90 | p99 | max | throughput |
|---|---|---|---|---|---|---|
| GET /healthz | 200 | 956µs | 2.2ms | 4.5ms | 5.0ms | 7734 req/s |
| GET /api/v1/nonexistent | 404 | 825µs | 2.8ms | 7.4ms | 8.3ms | 7470 req/s |
| GET /uploads/__baseline__missing.jpg | 404 | 1.2ms | 3.3ms | 5.6ms | 6.9ms | 6583 req/s |
| POST /api/v1/auth/login (dummy) | 401 + 429 | 1.4ms | 3.9ms | 65.9ms | 73.2ms | 2500 req/s |

Aggregate: 1200 requests, 4902 req/s.

## Findings

1. HTTP/middleware layer (healthz, JSON error envelope, static 404) is fast:
   p99 < 10ms, ~7k req/s on loopback.
2. Auth login is rate-limited: 12 attempts returned 401, then 288 returned 429 —
   confirms `AuthRateLimiter` is enforced. The 12 real 401s (DB lookup + bcrypt)
   drove the 65.9ms p99.
3. Loopback numbers bound server-side cost only; they are not representative of
   WAN/device latency.

## Not covered (next steps)

- Authed DB-bound endpoints (/me, /admin/*) — needs a seeded token flow.
- Concurrency above 10 and multi-instance behavior.
- Frontend (Web Vitals / Expo startup) — separate measurement.
- pprof — pending owner approval (security-sensitive).

## Reproduce

    go run scripts/load_baseline.go -target http://localhost:8090 -n 300 -c 10
