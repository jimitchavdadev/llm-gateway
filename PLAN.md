# Implementation Plan — `llm-gateway`

## Phase 1: Scaffold, Docs & Skills
- [x] Initialize standalone git repo and GitHub remote
- [x] Install project-local skills from `skills.sh` (including `e2e-testing-patterns`)
- [x] Write `README.md`, `PLAN.md`, `STATE.md`, `AGENTS.md`

## Phase 2: Core Types, Router & Semantic Cache
- [x] OpenAI chat completion request/response & SSE chunk types (`internal/types/types.go`)
- [x] Complexity router (simple vs hard prompt scoring + tier mapping, `internal/router/router.go`)
- [x] Exact + cosine-similarity semantic cache with TTL and LRU eviction (`internal/cache/`)

## Phase 3: Upstream Client, Circuit Breaker, Fallback & Telemetry
- [x] Streaming SSE & JSON upstream proxy with `http.Flusher` and exact TTFT measurement (`internal/proxy/`)
- [x] Per-upstream token bucket rate limiter, `429 Retry-After` backoff, circuit breaker, and fallback chain (`internal/resilience/`)
- [x] Lock-safe metrics collector tracking p50/p95/p99 TTFT, latency, tokens, and USD cost (`/metrics`, `/metrics?format=prom`)

## Phase 4: Integration Tests & Benchmarks
- [x] Race-tested E2E suite (`go test -race -v ./...`) covering SSE streaming, complexity routing, 429 fallback, breaker lifecycle, semantic cache hit/expiry, and concurrent load
- [x] Semantic cache lookup benchmark (`422.3 ns/op`)
