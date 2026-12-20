package proxy

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jimitchavdadev/llm-gateway/internal/metrics"
	"github.com/jimitchavdadev/llm-gateway/internal/types"
)

func makeStreamBackend(model string, delayPerChunk time.Duration, fail429FirstN *atomic.Int32) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req types.ChatRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if fail429FirstN != nil && fail429FirstN.Add(-1) >= 0 {
			w.Header().Set("Retry-After", "0")
			http.Error(w, `{"error":"rate_limit"}`, http.StatusTooManyRequests)
			return
		}
		if req.Stream {
			w.Header().Set("Content-Type", "text/event-stream")
			fl, _ := w.(http.Flusher)
			for _, tok := range []string{"Hello", " from ", model} {
				time.Sleep(delayPerChunk)
				chunk := types.StreamChunk{
					ID: "c1", Object: "chat.completion.chunk", Model: model,
					Choices: []types.StreamChoice{{Index: 0, Delta: types.StreamDelta{Content: tok}}},
				}
				b, _ := json.Marshal(chunk)
				_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
				if fl != nil {
					fl.Flush()
				}
			}
			_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
			if fl != nil {
				fl.Flush()
			}
			return
		}
		_ = json.NewEncoder(w).Encode(types.ChatResponse{
			ID: "r1", Model: model,
			Choices: []types.Choice{{Index: 0, Message: types.Message{Role: "assistant", Content: "ok:" + model}}},
			Usage:   types.Usage{PromptTokens: 20, CompletionTokens: 10, TotalTokens: 30},
		})
	}))
}

func TestGatewayE2ESSEFallbackCacheAndMetrics(t *testing.T) {
	var primary429 atomic.Int32
	primary429.Store(10) // always 429 so primary retries, trips breaker, and falls back
	primary := makeStreamBackend("strong-primary", 5*time.Millisecond, &primary429)
	defer primary.Close()

	cheap := makeStreamBackend("cheap-local", 5*time.Millisecond, nil)
	defer cheap.Close()

	cfg := types.GatewayConfig{
		SemanticThreshold:     0.78,
		CacheTTLSeconds:       60,
		CacheMaxEntries:       100,
		BreakerFailThreshold:  2,
		BreakerCooldownMS:     200,
		MaxRetriesPerUpstream: 1,
		Upstreams: []types.UpstreamConfig{
			{Name: "cheap", BaseURL: cheap.URL, Model: "cheap-local", Tier: "simple", CostPer1KInUSD: 0.001, CostPer1KOutUSD: 0.002, RateLimitPerSec: 100, RateLimitBurst: 50, TimeoutMS: 2000},
			{Name: "strong", BaseURL: primary.URL, Model: "strong-primary", Tier: "hard", CostPer1KInUSD: 0.01, CostPer1KOutUSD: 0.03, RateLimitPerSec: 100, RateLimitBurst: 50, TimeoutMS: 2000},
		},
	}

	gwSrv := httptest.NewServer(NewGateway(cfg).Handler())
	defer gwSrv.Close()

	// 1. Simple query -> SSE stream from cheap-local
	reqBody := `{"messages":[{"role":"user","content":"What is the capital of France?"}],"stream":true}`
	resp, err := http.Post(gwSrv.URL+"/v1/chat/completions", "application/json", strings.NewReader(reqBody))
	if err != nil {
		t.Fatal(err)
	}
	if resp.Header.Get("X-Route-Tier") != "simple" || resp.Header.Get("X-Cache") != "MISS" {
		t.Fatalf("unexpected headers: %v", resp.Header)
	}
	var streamed strings.Builder
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "data:") && !strings.Contains(line, "[DONE]") {
			var ch types.StreamChunk
			if json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data:"))), &ch) == nil && len(ch.Choices) > 0 {
				streamed.WriteString(ch.Choices[0].Delta.Content)
			}
		}
	}
	resp.Body.Close()
	if streamed.String() != "Hello from cheap-local" {
		t.Fatalf("unexpected streamed text: %q", streamed.String())
	}

	// 2. Near-duplicate semantic cache hit
	dupReq := `{"messages":[{"role":"user","content":"What is the capital city of France?"}],"stream":false}`
	resp2, err := http.Post(gwSrv.URL+"/v1/chat/completions", "application/json", strings.NewReader(dupReq))
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.Header.Get("X-Cache") != "HIT-SEMANTIC" {
		t.Fatalf("expected HIT-SEMANTIC, got %q", resp2.Header.Get("X-Cache"))
	}

	// 3. Hard query hits 429 on strong-primary and falls back to cheap-local
	hardReq := `{"messages":[{"role":"user","content":"Debug this concurrency deadlock in architecture"}],"stream":false}`
	resp3, err := http.Post(gwSrv.URL+"/v1/chat/completions", "application/json", strings.NewReader(hardReq))
	if err != nil {
		t.Fatal(err)
	}
	defer resp3.Body.Close()
	if resp3.Header.Get("X-Fallback-Used") != "true" || resp3.Header.Get("X-Upstream-Model") != "cheap-local" {
		t.Fatalf("expected fallback to cheap-local, got headers=%v", resp3.Header)
	}

	// 4. Verify concurrent requests & /metrics p95 TTFT
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			b := fmt.Sprintf(`{"messages":[{"role":"user","content":"query %d"}],"stream":false}`, i)
			r, err := http.Post(gwSrv.URL+"/v1/chat/completions", "application/json", bytes.NewBufferString(b))
			if err == nil {
				r.Body.Close()
			}
		}(i)
	}
	wg.Wait()

	mResp, err := http.Get(gwSrv.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer mResp.Body.Close()
	var snap metrics.Snapshot
	if err := json.NewDecoder(mResp.Body).Decode(&snap); err != nil {
		t.Fatal(err)
	}
	if snap.RequestsTotal < 13 || snap.FallbackCount < 1 || snap.CacheSemHits < 1 || snap.RateLimited429 < 2 || snap.TTFTp95MS <= 0 {
		t.Fatalf("unexpected metrics snapshot: %+v", snap)
	}
}
