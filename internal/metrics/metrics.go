package metrics

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
)

type Collector struct {
	mu               sync.Mutex
	RequestsTotal    int64
	StreamRequests   int64
	CacheExactHits   int64
	CacheSemHits     int64
	FallbackCount    int64
	RateLimited429   int64
	ErrorsTotal      int64
	PromptTokens     int64
	CompletionTokens int64
	TotalCostUSD     float64
	ByModelRequests  map[string]int64
	ByTierRequests   map[string]int64
	ttftSamplesMS    []float64
	latencySamplesMS []float64
	maxSamples       int
}

func NewCollector() *Collector {
	return &Collector{
		ByModelRequests: make(map[string]int64),
		ByTierRequests:  make(map[string]int64),
		maxSamples:      2048,
	}
}

func (m *Collector) RecordRequest(
	tier, model string,
	stream bool,
	cacheKind string,
	ttftMS, totalMS float64,
	promptTok, compTok int,
	costUSD float64,
	usedFallback bool,
	rateLimits int,
	err bool,
) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.RequestsTotal++
	if stream {
		m.StreamRequests++
	}
	switch cacheKind {
	case "HIT-EXACT":
		m.CacheExactHits++
	case "HIT-SEMANTIC":
		m.CacheSemHits++
	}
	if usedFallback {
		m.FallbackCount++
	}
	m.RateLimited429 += int64(rateLimits)
	if err {
		m.ErrorsTotal++
	}
	m.PromptTokens += int64(promptTok)
	m.CompletionTokens += int64(compTok)
	m.TotalCostUSD += costUSD
	if model != "" {
		m.ByModelRequests[model]++
	}
	if tier != "" {
		m.ByTierRequests[tier]++
	}
	if ttftMS >= 0 {
		m.ttftSamplesMS = appendBounded(m.ttftSamplesMS, ttftMS, m.maxSamples)
	}
	m.latencySamplesMS = appendBounded(m.latencySamplesMS, totalMS, m.maxSamples)
}

func appendBounded(s []float64, v float64, capMax int) []float64 {
	if len(s) >= capMax {
		copy(s, s[1:])
		s[len(s)-1] = v
		return s
	}
	return append(s, v)
}

func percentile(vals []float64, p float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	cp := make([]float64, len(vals))
	copy(cp, vals)
	sort.Float64s(cp)
	idx := int(math.Ceil((p/100.0)*float64(len(cp)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(cp) {
		idx = len(cp) - 1
	}
	return math.Round(cp[idx]*100) / 100
}

type Snapshot struct {
	RequestsTotal    int64            `json:"requests_total"`
	StreamRequests   int64            `json:"stream_requests"`
	CacheExactHits   int64            `json:"cache_exact_hits"`
	CacheSemHits     int64            `json:"cache_semantic_hits"`
	FallbackCount    int64            `json:"fallback_count"`
	RateLimited429   int64            `json:"rate_limited_429"`
	ErrorsTotal      int64            `json:"errors_total"`
	PromptTokens     int64            `json:"prompt_tokens"`
	CompletionTokens int64            `json:"completion_tokens"`
	TotalCostUSD     float64          `json:"total_cost_usd"`
	TTFTp50MS        float64          `json:"ttft_p50_ms"`
	TTFTp95MS        float64          `json:"ttft_p95_ms"`
	TTFTp99MS        float64          `json:"ttft_p99_ms"`
	LatencyP95MS     float64          `json:"latency_p95_ms"`
	ByModelRequests  map[string]int64 `json:"by_model_requests"`
	ByTierRequests   map[string]int64 `json:"by_tier_requests"`
}

func (m *Collector) Snapshot() Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()

	models := make(map[string]int64, len(m.ByModelRequests))
	for k, v := range m.ByModelRequests {
		models[k] = v
	}
	tiers := make(map[string]int64, len(m.ByTierRequests))
	for k, v := range m.ByTierRequests {
		tiers[k] = v
	}
	return Snapshot{
		RequestsTotal:    m.RequestsTotal,
		StreamRequests:   m.StreamRequests,
		CacheExactHits:   m.CacheExactHits,
		CacheSemHits:     m.CacheSemHits,
		FallbackCount:    m.FallbackCount,
		RateLimited429:   m.RateLimited429,
		ErrorsTotal:      m.ErrorsTotal,
		PromptTokens:     m.PromptTokens,
		CompletionTokens: m.CompletionTokens,
		TotalCostUSD:     math.Round(m.TotalCostUSD*1e6) / 1e6,
		TTFTp50MS:        percentile(m.ttftSamplesMS, 50),
		TTFTp95MS:        percentile(m.ttftSamplesMS, 95),
		TTFTp99MS:        percentile(m.ttftSamplesMS, 99),
		LatencyP95MS:     percentile(m.latencySamplesMS, 95),
		ByModelRequests:  models,
		ByTierRequests:   tiers,
	}
}

func (m *Collector) PrometheusText() string {
	s := m.Snapshot()
	var b strings.Builder
	fmt.Fprintf(&b, "llm_gateway_requests_total %d\n", s.RequestsTotal)
	fmt.Fprintf(&b, "llm_gateway_stream_requests_total %d\n", s.StreamRequests)
	fmt.Fprintf(&b, "llm_gateway_cache_hits_total{kind=\"exact\"} %d\n", s.CacheExactHits)
	fmt.Fprintf(&b, "llm_gateway_cache_hits_total{kind=\"semantic\"} %d\n", s.CacheSemHits)
	fmt.Fprintf(&b, "llm_gateway_fallbacks_total %d\n", s.FallbackCount)
	fmt.Fprintf(&b, "llm_gateway_ttft_p95_ms %.2f\n", s.TTFTp95MS)
	fmt.Fprintf(&b, "llm_gateway_cost_usd_total %.6f\n", s.TotalCostUSD)
	return b.String()
}
