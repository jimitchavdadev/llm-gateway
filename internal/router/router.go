package router

import (
	"strings"

	"github.com/jimitchavdadev/llm-gateway/internal/types"
)

type RouteDecision struct {
	Tier      string
	Score     int
	Reason    string
	Upstreams []types.UpstreamConfig
}

var hardKeywords = []string{
	"```", "architecture", "algorithm", "concurrency", "deadlock",
	"prove", "refactor", "optimize", "step-by-step", "seccomp", "sql",
}

func ScoreComplexity(req types.ChatRequest) (int, string) {
	score := 0
	var reasons []string

	totalChars := 0
	for _, m := range req.Messages {
		totalChars += len(m.Content)
	}
	if totalChars > 600 {
		score += 2
		reasons = append(reasons, "long_prompt")
	} else if totalChars > 220 {
		score += 1
		reasons = append(reasons, "medium_prompt")
	}

	if len(req.Messages) > 4 {
		score += 1
		reasons = append(reasons, "multi_turn")
	}
	if len(req.Tools) > 0 {
		score += 2
		reasons = append(reasons, "tool_schemas")
	}

	joined := strings.ToLower(ConcatMessages(req.Messages))
	for _, kw := range hardKeywords {
		if strings.Contains(joined, kw) {
			score += 2
			reasons = append(reasons, "kw:"+kw)
			break
		}
	}

	if len(reasons) == 0 {
		return score, "short_simple_query"
	}
	return score, strings.Join(reasons, "+")
}

func ConcatMessages(msgs []types.Message) string {
	var b strings.Builder
	for i, m := range msgs {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(m.Role)
		b.WriteString(": ")
		b.WriteString(m.Content)
	}
	return b.String()
}

func Route(req types.ChatRequest, explicitTier string, upstreams []types.UpstreamConfig) RouteDecision {
	score, reason := ScoreComplexity(req)
	tier := "simple"
	if score >= 2 {
		tier = "hard"
	}
	if explicitTier == "simple" || explicitTier == "hard" {
		tier = explicitTier
		reason = "header_override:" + explicitTier
	}

	var primary, fallback []types.UpstreamConfig
	for _, u := range upstreams {
		if u.Tier == tier {
			primary = append(primary, u)
		} else {
			fallback = append(fallback, u)
		}
	}
	ordered := append(primary, fallback...)
	return RouteDecision{
		Tier:      tier,
		Score:     score,
		Reason:    reason,
		Upstreams: ordered,
	}
}
