package cache

import (
	"testing"
	"time"

	"github.com/jimitchavdadev/llm-gateway/internal/types"
)

func TestSemanticCacheExactNearDupAndExpiry(t *testing.T) {
	c := NewSemanticCache(0.75, 120*time.Millisecond, 2)
	resp := types.ChatResponse{
		ID:    "1",
		Model: "cheap-model",
		Choices: []types.Choice{{
			Index:   0,
			Message: types.Message{Role: "assistant", Content: "Paris"},
		}},
	}
	c.Store("user: What is the capital of France?", resp)

	// Exact normalized hit
	hit1 := c.Lookup("user: what is the capital of france")
	if hit1.Kind != HitExact || hit1.Response.Choices[0].Message.Content != "Paris" {
		t.Fatalf("expected HitExact, got %+v", hit1)
	}

	// Near-duplicate semantic hit
	hit2 := c.Lookup("user: What is the capital city of France please?")
	if hit2.Kind != HitSemantic {
		t.Fatalf("expected HitSemantic for near-duplicate, got %+v (sim=%.3f)", hit2.Kind, hit2.Similarity)
	}

	// Unrelated query must miss
	miss := c.Lookup("user: Explain Rust LSM tree compaction and bloom filters")
	if miss.Kind != Miss {
		t.Fatalf("expected Miss for unrelated query, got %+v", miss)
	}

	// TTL expiration
	time.Sleep(150 * time.Millisecond)
	expired := c.Lookup("user: What is the capital of France?")
	if expired.Kind != Miss {
		t.Fatalf("expected Miss after TTL expiry, got %+v", expired)
	}
}

func BenchmarkSemanticCacheLookup(b *testing.B) {
	c := NewSemanticCache(0.85, time.Minute, 200)
	resp := types.ChatResponse{ID: "x", Model: "m"}
	for i := 0; i < 100; i++ {
		c.Store("user: sample prompt number "+string(rune('a'+i%26)), resp)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = c.Lookup("user: sample prompt number a")
	}
}
