# Implementation Plan — `llm-gateway`

## Phase 1: Scaffold, Docs & Skills
- [x] Initialize standalone git repo and GitHub remote
- [x] Install project-local skills from `skills.sh`
- [x] Write `README.md`, `PLAN.md`, `STATE.md`, `AGENTS.md`

## Phase 2: Core Types, Router & Semantic Cache
- [ ] OpenAI chat completion request/response & SSE chunk types
- [ ] Complexity router (simple vs hard prompt scoring + tier mapping)
- [ ] Exact + cosine-similarity semantic cache with TTL, LRU eviction, and stampede coalescing

## Phase 3: Upstream Client, Circuit Breaker, Fallback & Telemetry
- [ ] Streaming SSE & JSON upstream proxy with `http.Flusher` and client-disconnect propagation
- [ ] Per-upstream token bucket rate limiter, `429 Retry-After` backoff, circuit breaker, and fallback chain
- [ ] Lock-safe metrics collector tracking p50/p95/p99 TTFT, latency, token usage, and USD cost (`/metrics`)

## Phase 4: Integration Tests & Benchmarks
- [ ] `httptest` suite with simulated streaming upstreams: SSE TTFT measurement, complexity routing, 429 fallback recovery, circuit breaker trip/recovery, semantic cache near-duplicate hit, and `-race` concurrency verification
- [ ] Go benchmarks for router + semantic cache lookup latency
