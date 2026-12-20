package types

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatRequest struct {
	Model       string           `json:"model,omitempty"`
	Messages    []Message        `json:"messages"`
	Stream      bool             `json:"stream,omitempty"`
	Temperature *float64         `json:"temperature,omitempty"`
	MaxTokens   int              `json:"max_tokens,omitempty"`
	Tools       []map[string]any `json:"tools,omitempty"`
}

type Choice struct {
	Index        int     `json:"index"`
	Message      Message `json:"message"`
	FinishReason string  `json:"finish_reason"`
}

type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type ChatResponse struct {
	ID      string   `json:"id"`
	Object  string   `json:"object"`
	Created int64    `json:"created"`
	Model   string   `json:"model"`
	Choices []Choice `json:"choices"`
	Usage   Usage    `json:"usage"`
}

type StreamDelta struct {
	Role    string `json:"role,omitempty"`
	Content string `json:"content,omitempty"`
}

type StreamChoice struct {
	Index        int         `json:"index"`
	Delta        StreamDelta `json:"delta"`
	FinishReason *string     `json:"finish_reason"`
}

type StreamChunk struct {
	ID      string         `json:"id"`
	Object  string         `json:"object"`
	Created int64          `json:"created"`
	Model   string         `json:"model"`
	Choices []StreamChoice `json:"choices"`
}

type UpstreamConfig struct {
	Name              string  `json:"name"`
	BaseURL           string  `json:"base_url"`
	APIKey            string  `json:"api_key,omitempty"`
	Model             string  `json:"model"`
	Tier              string  `json:"tier"` // "simple" | "hard"
	CostPer1KInUSD    float64 `json:"cost_per_1k_in_usd"`
	CostPer1KOutUSD   float64 `json:"cost_per_1k_out_usd"`
	RateLimitPerSec   float64 `json:"rate_limit_per_sec"`
	RateLimitBurst    int     `json:"rate_limit_burst"`
	TimeoutMS         int     `json:"timeout_ms"`
}

type GatewayConfig struct {
	ListenAddr            string           `json:"listen_addr"`
	SemanticThreshold     float64          `json:"semantic_threshold"`
	CacheTTLSeconds       int              `json:"cache_ttl_seconds"`
	CacheMaxEntries       int              `json:"cache_max_entries"`
	BreakerFailThreshold  int              `json:"breaker_fail_threshold"`
	BreakerCooldownMS     int              `json:"breaker_cooldown_ms"`
	MaxRetriesPerUpstream int              `json:"max_retries_per_upstream"`
	Upstreams             []UpstreamConfig `json:"upstreams"`
}
