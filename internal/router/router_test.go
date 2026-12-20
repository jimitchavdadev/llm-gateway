package router

import (
	"testing"

	"github.com/jimitchavdadev/llm-gateway/internal/types"
)

func TestComplexityRoutingAndOverrides(t *testing.T) {
	ups := []types.UpstreamConfig{
		{Name: "cheap", Model: "qwen-3b", Tier: "simple"},
		{Name: "strong", Model: "gpt-4o", Tier: "hard"},
	}

	simpleReq := types.ChatRequest{
		Messages: []types.Message{{Role: "user", Content: "Hi, what is 2+2?"}},
	}
	dec := Route(simpleReq, "", ups)
	if dec.Tier != "simple" || dec.Upstreams[0].Name != "cheap" {
		t.Fatalf("expected simple->cheap, got %+v", dec)
	}

	hardReq := types.ChatRequest{
		Messages: []types.Message{{Role: "user", Content: "Debug this concurrency deadlock in ```go\nfunc main(){}\n```"}},
	}
	decHard := Route(hardReq, "", ups)
	if decHard.Tier != "hard" || decHard.Upstreams[0].Name != "strong" {
		t.Fatalf("expected hard->strong, got %+v", decHard)
	}

	decOverride := Route(simpleReq, "hard", ups)
	if decOverride.Tier != "hard" || decOverride.Upstreams[0].Name != "strong" {
		t.Fatalf("expected header override to hard, got %+v", decOverride)
	}
}
