# llm-gateway

`llm-gateway` is an OpenAI-compatible HTTP reverse proxy written in Go 1.24+ standard library. It streams tokens incrementally over Server-Sent Events (`text/event-stream`), routes requests between cheap and strong upstream tiers by prompt complexity, survives `429` rate limits via `Retry-After` backoff and circuit breakers, caches exact and near-duplicate queries, and reports p50/p95/p99 Time-To-First-Token (TTFT) and USD cost metrics.

Read [ARCHITECTURE.md](ARCHITECTURE.md) for the request lifecycle, complexity scoring rules, resilience state machines, and semantic cache internals.

## Purpose and scope

Production LLM backends rarely call a single model endpoint directly. Traffic needs cheap local or small models for trivial prompts, fallback chains when primary providers throttle with HTTP `429`, caching for repeated queries, and tail-latency telemetry separating TTFT from total stream duration.

`llm-gateway` implements that proxy layer using Go's `net/http` and `http.Flusher` without external middleware frameworks or Redis dependencies. It targets OpenAI `/v1/chat/completions` JSON and SSE formats.

## Build and quickstart

Requirements: Go 1.24+ (tested on Go 1.27.5).

```bash
go test -race -v ./...
go run ./cmd/gateway --config config.example.json
```

Sample request with SSE streaming:

```bash
curl -N http://127.0.0.1:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"messages":[{"role":"user","content":"What is the capital of France?"}],"stream":true}'
```

## HTTP endpoints and headers

| Endpoint / Header | Behavior |
|---|---|
| `POST /v1/chat/completions` | Proxies JSON or SSE (`stream: true`) requests through cache, router, and upstream fallback chain |
| `GET /metrics` | Returns JSON snapshot (`requests_total`, cache hits, fallbacks, `429` count, tokens, USD cost, `ttft_p50_ms`, `ttft_p95_ms`, `ttft_p99_ms`) |
| `GET /metrics?format=prom` | Returns Prometheus text exposition metrics |
| `GET /health` | Returns per-upstream circuit breaker states (`closed`, `open`, `half_open`) |
| `X-Route-Tier` (request) | Optional override (`simple` or `hard`) bypassing complexity scoring |
| `X-Cache-Bypass: true` (request) | Skips cache lookup for the request |
| `X-Cache`, `X-Cache-Similarity`, `X-Route-Tier`, `X-Fallback-Used`, `X-Upstream-Model` (response) | Routing and cache diagnostics attached to every response |

## Configuration

`config.example.json` configures `listen_addr`, `semantic_threshold`, `cache_ttl_seconds`, `cache_max_entries`, `breaker_fail_threshold`, `breaker_cooldown_ms`, `max_retries_per_upstream`, and an array of `upstreams` (`name`, `base_url`, `api_key`, `model`, `tier`, `cost_per_1k_in_usd`, `cost_per_1k_out_usd`, `rate_limit_per_sec`, `rate_limit_burst`, `timeout_ms`).

## Verification and benchmarks

Run the race-detector suite and cache benchmark:

```bash
go test -race -v ./...
go test -bench=. ./internal/cache
```

All tests pass under `-race`, covering complexity routing and header overrides, exact and near-duplicate semantic cache hits with TTL expiry, token bucket refill and circuit breaker transitions, SSE chunk streaming over `httptest`, automatic `429` fallback, and concurrent `/metrics` updates. `BenchmarkSemanticCacheLookup-8` measured `422.3 ns/op` over 100 cached entries.
