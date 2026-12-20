# System architecture

`llm-gateway` processes every `/v1/chat/completions` request sequentially through cache lookup, complexity routing, and an ordered upstream attempt loop guarded by per-upstream token buckets and circuit breakers.

## Request flow

```
POST /v1/chat/completions
   |
   +--> SemanticCache.Lookup(promptText)  [unless X-Cache-Bypass: true]
   |       |-- HIT-EXACT / HIT-SEMANTIC --> emit JSON or cached SSE chunk; record TTFT & hit
   |       +-- MISS
   |
   v
router.Route(req, X-Route-Tier, upstreams) -> ordered [primary tier..., fallback tier...]
   |
   v
for each upstream in decision.Upstreams:
   |-- skip if !breaker.Allow() or !limiter.Allow()
   |-- retry up to max_retries_per_upstream on HTTP 429 or 5xx (Retry-After + exp backoff + jitter)
   |-- on stream=true: ForwardSSEStream -> flush lines incrementally, measure TTFT on first token
   |-- on success: breaker.RecordSuccess(), cache.Store(), record cost + TTFT + latency
   +-- on failure: breaker.RecordFailure(), move to next upstream in fallback list
```

## Code architecture

| File | Responsibility | Key symbols |
|---|---|---|
| `cmd/gateway/main.go` | Config loading, HTTP server startup, `SIGINT`/`SIGTERM` shutdown | `main` |
| `internal/types/types.go` | OpenAI request, response, SSE chunk, and gateway config structs | `ChatRequest`, `StreamChunk`, `GatewayConfig` |
| `internal/router/router.go` | Prompt complexity scorer and tier ordering | `ScoreComplexity`, `Route` |
| `internal/cache/embedder.go` | Text normalization and 128-dim L2-normalized feature-hashing embedder | `LocalEmbed`, `CosineSimilarity` |
| `internal/cache/semantic_cache.go` | Exact map + cosine scan with TTL expiry and `container/list` LRU eviction | `SemanticCache`, `Lookup`, `Store` |
| `internal/resilience/ratelimit.go` | Token bucket limiter and `Retry-After` backoff helper | `TokenBucket`, `RetryDelay` |
| `internal/resilience/breaker.go` | Three-state (`closed`, `open`, `half_open`) per-upstream circuit breaker | `CircuitBreaker` |
| `internal/metrics/metrics.go` | Rolling 2,048-sample TTFT/latency percentiles, token/cost totals, JSON/Prometheus views | `Collector`, `Snapshot` |
| `internal/proxy/upstream.go` | Non-streaming HTTP client and SSE scanner with `http.Flusher` and TTFT capture | `ForwardNonStream`, `ForwardSSEStream` |
| `internal/proxy/handler.go` | HTTP routing, cache integration, retry/fallback loop, metrics recording | `Gateway`, `NewGateway` |
| `internal/proxy/helpers.go` | Cost accounting, cached SSE replay, JSON response writer | `computeCost`, `writeCachedSSE`, `writeJSON` |

## Complexity routing and semantic cache

`ScoreComplexity` assigns points for prompt size (`>220` chars `+1`, `>600` chars `+2`), multi-turn history (`>4` messages `+1`), tool schemas (`+2`), and reasoning/code markers such as code fences, `architecture`, `concurrency`, `deadlock`, or `sql` (`+2`). Requests scoring `>= 2` route to `hard` upstreams first with `simple` upstreams appended as fallbacks; lower scores invert that order.

`SemanticCache` checks normalized text keys in an O(1) map first (`HIT-EXACT`), then embeds the prompt into a 128-dimensional dense vector using word unigrams (`2.0`), bigrams (`1.5`), and character trigrams (`0.75`). Entries scoring at or above `SemanticThreshold` return `HIT-SEMANTIC` and move to the front of the LRU list.

## Design choices and known limits

- **Local feature hashing over remote embeddings**: Hashing n-grams into 128 floats runs in under half a microsecond locally without adding an extra embedding network round-trip on the critical path. It captures lexical paraphrase overlap well (`"capital of France"` vs `"capital city of France"`) but cannot match pure synonyms with disjoint words.
- **Bounded rolling sample window for percentiles**: `Collector` retains the latest 2,048 TTFT and latency samples under a mutex rather than implementing an HDR histogram, trading exact long-horizon quantiles for simplicity and constant memory.
- **Fallback semantics on stream start**: Once `ForwardSSEStream` writes `200 OK` headers and flushes tokens to the client, a mid-stream upstream disconnect cannot transparently retry a different provider without corrupting the open event stream.
