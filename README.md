# llm-gateway

A production-style **LLM API Gateway** in **Go 1.27** featuring **SSE token streaming**, **prompt-complexity routing**, **rate-limit survival & fallback chains**, **semantic caching**, and **p95 TTFT / cost telemetry**.

## Why Go?
- First-class `net/http` streaming (`http.Flusher`) with minimal memory per concurrent SSE stream.
- Native goroutines, `context.Context` cancellation propagation, `sync/atomic` lock-free metrics, and built-in race detector (`go test -race`).
- Single static binary (~10 MB), well below the 1 GB folder cap.

## Architecture
- **OpenAI-Compatible Proxy (`/v1/chat/completions`)**:
  - Supports both non-streaming JSON and **Server-Sent Events (`text/event-stream`)** streaming (`stream: true`), flushing delta chunks incrementally while accurately capturing **Time-To-First-Token (TTFT)**.
- **Complexity Router**:
  - Analyzes prompt length, code blocks, multi-step reasoning cues, tool schemas, and explicit routing headers (`X-Route-Tier`) to send simple queries to a cheap/local model tier and hard queries to a strong model tier.
- **Resilience & Rate-Limit Survival**:
  - Token-bucket per-upstream rate limiter + `Retry-After` aware retries with exponential backoff & jitter.
  - Per-provider **Circuit Breaker** (`closed` -> `open` -> `half-open`) + ordered **Fallback Chain** (e.g. `strong-primary` -> `strong-backup` -> `local-fallback`).
- **Semantic Cache**:
  - Exact normalized key lookup + cosine similarity vector index over dense embeddings (pluggable upstream embedding provider + built-in deterministic character/word n-gram projection fallback for zero-dependency local operation), TTL expiration, and `X-Cache: HIT-EXACT | HIT-SEMANTIC | MISS` headers.
- **Observability (`/metrics` & `/health`)**:
  - Exact streaming/non-streaming request counts, cache hits, fallback triggers, per-model token & USD cost accounting, and rolling **p50 / p95 / p99 TTFT** and total latency histograms.

## Quickstart
```bash
go test -race ./...
go run ./cmd/gateway --config config.example.json
```

## Git Workflow
- Never commit directly to `main`.
- Implement phases on a feature branch, verify `go test -race ./...` and benchmarks, then merge into `main`.
