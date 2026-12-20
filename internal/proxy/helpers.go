package proxy

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/jimitchavdadev/llm-gateway/internal/types"
)

func computeCost(up types.UpstreamConfig, u types.Usage) float64 {
	return (float64(u.PromptTokens)/1000.0)*up.CostPer1KInUSD + (float64(u.CompletionTokens)/1000.0)*up.CostPer1KOutUSD
}

func writeCachedSSE(w http.ResponseWriter, resp types.ChatResponse) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	content := ""
	if len(resp.Choices) > 0 {
		content = resp.Choices[0].Message.Content
	}
	stop := "stop"
	chunk := types.StreamChunk{
		ID: resp.ID, Object: "chat.completion.chunk", Created: resp.Created, Model: resp.Model,
		Choices: []types.StreamChoice{{Index: 0, Delta: types.StreamDelta{Role: "assistant", Content: content}, FinishReason: &stop}},
	}
	b, _ := json.Marshal(chunk)
	_, _ = fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", b)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
