package proxy

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jimitchavdadev/llm-gateway/internal/types"
)

type UpstreamError struct {
	StatusCode int
	RetryAfter string
	Message    string
}

func (e *UpstreamError) Error() string {
	return fmt.Sprintf("upstream HTTP %d: %s", e.StatusCode, e.Message)
}

func (e *UpstreamError) Retryable() bool {
	return e.StatusCode == http.StatusTooManyRequests || e.StatusCode >= 500
}

type StreamResult struct {
	TTFTMS   float64
	Response types.ChatResponse
}

func ForwardNonStream(
	ctx context.Context,
	client *http.Client,
	up types.UpstreamConfig,
	reqBody types.ChatRequest,
) (types.ChatResponse, error) {
	reqBody.Model = up.Model
	reqBody.Stream = false
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return types.ChatResponse{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(up.BaseURL, "/")+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return types.ChatResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if up.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+up.APIKey)
	}

	resp, err := client.Do(httpReq)
	if err != nil {
		return types.ChatResponse{}, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return types.ChatResponse{}, err
	}
	if resp.StatusCode >= 400 {
		return types.ChatResponse{}, &UpstreamError{
			StatusCode: resp.StatusCode,
			RetryAfter: resp.Header.Get("Retry-After"),
			Message:    string(raw),
		}
	}

	var out types.ChatResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return types.ChatResponse{}, err
	}
	if out.Model == "" {
		out.Model = up.Model
	}
	return out, nil
}

func ForwardSSEStream(
	ctx context.Context,
	client *http.Client,
	up types.UpstreamConfig,
	reqBody types.ChatRequest,
	w http.ResponseWriter,
	start time.Time,
	extraHeaders map[string]string,
) (StreamResult, error) {
	reqBody.Model = up.Model
	reqBody.Stream = true
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return StreamResult{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(up.BaseURL, "/")+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return StreamResult{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	if up.APIKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+up.APIKey)
	}

	resp, err := client.Do(httpReq)
	if err != nil {
		return StreamResult{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(resp.Body)
		return StreamResult{}, &UpstreamError{
			StatusCode: resp.StatusCode,
			RetryAfter: resp.Header.Get("Retry-After"),
			Message:    string(raw),
		}
	}

	flusher, _ := w.(http.Flusher)
	for k, v := range extraHeaders {
		w.Header().Set(k, v)
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	if flusher != nil {
		flusher.Flush()
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	ttft := -1.0
	var contentBuf strings.Builder

	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "data:") {
			dataStr := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if dataStr != "" && dataStr != "[DONE]" {
				var chunk types.StreamChunk
				if json.Unmarshal([]byte(dataStr), &chunk) == nil && len(chunk.Choices) > 0 {
					delta := chunk.Choices[0].Delta.Content
					if delta != "" {
						if ttft < 0 {
							ttft = float64(time.Since(start).Microseconds()) / 1000.0
						}
						contentBuf.WriteString(delta)
					}
				}
			}
		}
		_, _ = fmt.Fprintf(w, "%s\n", line)
		if flusher != nil && line == "" {
			flusher.Flush()
		}
	}
	if flusher != nil {
		flusher.Flush()
	}
	if ttft < 0 {
		ttft = float64(time.Since(start).Microseconds()) / 1000.0
	}

	synth := types.ChatResponse{
		ID:      fmt.Sprintf("chatcmpl-stream-%d", time.Now().UnixNano()),
		Object:  "chat.completion",
		Created: time.Now().Unix(),
		Model:   up.Model,
		Choices: []types.Choice{{Index: 0, Message: types.Message{Role: "assistant", Content: contentBuf.String()}, FinishReason: "stop"}},
		Usage:   types.Usage{PromptTokens: max(1, len(reqBody.Messages)*12), CompletionTokens: max(1, len(contentBuf.String())/4)},
	}
	synth.Usage.TotalTokens = synth.Usage.PromptTokens + synth.Usage.CompletionTokens
	return StreamResult{TTFTMS: ttft, Response: synth}, scanner.Err()
}
