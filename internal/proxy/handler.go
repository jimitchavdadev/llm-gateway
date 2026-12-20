package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jimitchavdadev/llm-gateway/internal/cache"
	"github.com/jimitchavdadev/llm-gateway/internal/metrics"
	"github.com/jimitchavdadev/llm-gateway/internal/resilience"
	"github.com/jimitchavdadev/llm-gateway/internal/router"
	"github.com/jimitchavdadev/llm-gateway/internal/types"
)

type Gateway struct {
	cfg      types.GatewayConfig
	cache    *cache.SemanticCache
	metrics  *metrics.Collector
	breakers map[string]*resilience.CircuitBreaker
	limiters map[string]*resilience.TokenBucket
	client   *http.Client
}

func NewGateway(cfg types.GatewayConfig) *Gateway {
	breakers := make(map[string]*resilience.CircuitBreaker, len(cfg.Upstreams))
	limiters := make(map[string]*resilience.TokenBucket, len(cfg.Upstreams))
	for _, u := range cfg.Upstreams {
		breakers[u.Name] = resilience.NewCircuitBreaker(cfg.BreakerFailThreshold, time.Duration(cfg.BreakerCooldownMS)*time.Millisecond)
		limiters[u.Name] = resilience.NewTokenBucket(u.RateLimitPerSec, u.RateLimitBurst)
	}
	ttl := time.Duration(max(1, cfg.CacheTTLSeconds)) * time.Second
	return &Gateway{
		cfg:      cfg,
		cache:    cache.NewSemanticCache(cfg.SemanticThreshold, ttl, cfg.CacheMaxEntries),
		metrics:  metrics.NewCollector(),
		breakers: breakers,
		limiters: limiters,
		client:   &http.Client{},
	}
}

func (g *Gateway) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/chat/completions", g.handleChat)
	mux.HandleFunc("/metrics", g.handleMetrics)
	mux.HandleFunc("/health", g.handleHealth)
	return mux
}

func (g *Gateway) handleHealth(w http.ResponseWriter, _ *http.Request) {
	states := make(map[string]string, len(g.breakers))
	for k, cb := range g.breakers {
		states[k] = string(cb.State())
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "breakers": states})
}

func (g *Gateway) handleMetrics(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("format") == "prom" {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		_, _ = w.Write([]byte(g.metrics.PrometheusText()))
		return
	}
	writeJSON(w, http.StatusOK, g.metrics.Snapshot())
}

func (g *Gateway) handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	start := time.Now()
	var req types.ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}
	if len(req.Messages) == 0 {
		http.Error(w, "messages cannot be empty", http.StatusBadRequest)
		return
	}

	promptText := router.ConcatMessages(req.Messages)
	decision := router.Route(req, r.Header.Get("X-Route-Tier"), g.cfg.Upstreams)

	if r.Header.Get("X-Cache-Bypass") != "true" {
		if hit := g.cache.Lookup(promptText); hit.Kind != cache.Miss {
			totalMS := float64(time.Since(start).Microseconds()) / 1000.0
			w.Header().Set("X-Cache", string(hit.Kind))
			w.Header().Set("X-Cache-Similarity", fmt.Sprintf("%.3f", hit.Similarity))
			w.Header().Set("X-Route-Tier", decision.Tier)
			if req.Stream {
				writeCachedSSE(w, hit.Response)
			} else {
				writeJSON(w, http.StatusOK, hit.Response)
			}
			g.metrics.RecordRequest(decision.Tier, hit.Response.Model, req.Stream, string(hit.Kind), totalMS, totalMS, 0, 0, 0, false, 0, false)
			return
		}
	}

	rateLimits := 0
	for idx, up := range decision.Upstreams {
		if !g.breakers[up.Name].Allow() || !g.limiters[up.Name].Allow() {
			continue
		}
		usedFallback := idx > 0
		for attempt := 0; attempt <= max(0, g.cfg.MaxRetriesPerUpstream); attempt++ {
			timeout := time.Duration(max(500, up.TimeoutMS)) * time.Millisecond
			ctx, cancel := context.WithTimeout(r.Context(), timeout)
			headers := map[string]string{
				"X-Cache":          string(cache.Miss),
				"X-Route-Tier":     decision.Tier,
				"X-Route-Reason":   decision.Reason,
				"X-Upstream-Model": up.Model,
				"X-Fallback-Used":  fmt.Sprintf("%v", usedFallback),
			}
			var err error
			if req.Stream {
				var sres StreamResult
				sres, err = ForwardSSEStream(ctx, g.client, up, req, w, start, headers)
				cancel()
				if err == nil {
					g.breakers[up.Name].RecordSuccess()
					g.cache.Store(promptText, sres.Response)
					totalMS := float64(time.Since(start).Microseconds()) / 1000.0
					cost := computeCost(up, sres.Response.Usage)
					g.metrics.RecordRequest(decision.Tier, up.Model, true, string(cache.Miss), sres.TTFTMS, totalMS, sres.Response.Usage.PromptTokens, sres.Response.Usage.CompletionTokens, cost, usedFallback, rateLimits, false)
					return
				}
			} else {
				var resp types.ChatResponse
				resp, err = ForwardNonStream(ctx, g.client, up, req)
				cancel()
				if err == nil {
					g.breakers[up.Name].RecordSuccess()
					g.cache.Store(promptText, resp)
					totalMS := float64(time.Since(start).Microseconds()) / 1000.0
					cost := computeCost(up, resp.Usage)
					for k, v := range headers {
						w.Header().Set(k, v)
					}
					writeJSON(w, http.StatusOK, resp)
					g.metrics.RecordRequest(decision.Tier, up.Model, false, string(cache.Miss), totalMS, totalMS, resp.Usage.PromptTokens, resp.Usage.CompletionTokens, cost, usedFallback, rateLimits, false)
					return
				}
			}

			var uerr *UpstreamError
			if errors.As(err, &uerr) && uerr.StatusCode == http.StatusTooManyRequests {
				rateLimits++
			}
			if errors.As(err, &uerr) && uerr.Retryable() && attempt < g.cfg.MaxRetriesPerUpstream {
				select {
				case <-r.Context().Done():
					return
				case <-time.After(resilience.RetryDelay(attempt, uerr.RetryAfter)):
					continue
				}
			}
			g.breakers[up.Name].RecordFailure()
			break
		}
	}

	totalMS := float64(time.Since(start).Microseconds()) / 1000.0
	g.metrics.RecordRequest(decision.Tier, "", req.Stream, string(cache.Miss), -1, totalMS, 0, 0, 0, true, rateLimits, true)
	http.Error(w, "all upstream providers exhausted or circuit-open", http.StatusBadGateway)
}
