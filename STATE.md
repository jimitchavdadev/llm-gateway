# Project State — `llm-gateway`

- **Status**: Phases 1–4 Complete, verified with `go test -race -v ./...`, and merged to `main`
- **Active Branch**: `main` (merged from `feat/implementation-phases`)
- **Last Verified Commands**:
  - `go test -race -v ./...`: all packages passed (`internal/cache`, `internal/proxy`, `internal/resilience`, `internal/router`)
  - `go test -bench=. ./internal/cache`: `BenchmarkSemanticCacheLookup-8  422.3 ns/op`
- **Folder Size Cap**: < 1 GB (currently `1.8M`)

## Where We Left Off
Full Go LLM gateway (SSE proxy with `http.Flusher`, complexity router, token bucket + `429 Retry-After` backoff + circuit breaker + fallback chain, exact + semantic cosine cache, p95 TTFT & cost telemetry) is complete and verified.

## Resume Checklist & Next Ideas
1. Run `go test -race -v ./...` to verify all concurrency, SSE, fallback, and cache tests.
2. Run locally with `go run ./cmd/gateway --config config.example.json`.
3. Next ideas: pluggable remote `/v1/embeddings` client for semantic cache alongside local projection, and streaming response reconstruction for exact-token cache replay.
