// Package llm implements unified HTTP protocol adapters for OpenAI-compatible,
// Anthropic, Gemini, and Ollama models with explicit timeouts, bounded response
// sizes, structured tool calling, and streaming output.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

const (
	defaultHTTPTimeout    = 90 * time.Second
	maxResponseBodyBytes  = 4 << 20 // 4 MiB hard ceiling per upstream response
	maxErrorSnippetBytes  = 512
	defaultMaxTokensValue = 2048
)

// ToolDefinition declares a restricted read-only tool schema exposed to a model.
type ToolDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

// ToolCall represents a single structured tool invocation requested by the model.
type ToolCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// Message represents one turn in a model conversation (system, user, assistant, or tool).
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolName   string     `json:"toolName,omitempty"`
	ToolCallID string     `json:"toolCallId,omitempty"`
	ToolCalls  []ToolCall `json:"toolCalls,omitempty"`
}

// DeltaFunc receives streamed text fragments as they arrive from the upstream provider.
type DeltaFunc func(delta string)

// Request encapsulates a manually selected model invocation with explicit limits.
type Request struct {
	Model       string
	Messages    []Message
	Tools       []ToolDefinition
	MaxTokens   int
	Temperature float64
	Stream      bool
	OnDelta     DeltaFunc
}

// Response captures assistant text, requested tool calls, and token usage counts.
type Response struct {
	Content      string
	ToolCalls    []ToolCall
	InputTokens  int
	OutputTokens int
	FinishReason string
}

// Provider abstracts upstream LLM HTTP protocols without persisting credentials.
type Provider interface {
	ProviderID() string
	Complete(ctx context.Context, req Request) (Response, error)
}

// ProviderConfig supplies transient per-invocation connection settings and API key.
type ProviderConfig struct {
	Provider   string
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
	Timeout    time.Duration
}

// NewProvider constructs the protocol adapter matching cfg.Provider.
func NewProvider(cfg ProviderConfig) (Provider, error) {
	client := cfg.HTTPClient
	if client == nil {
		client = newBoundedHTTPClient(cfg.Timeout)
	}
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")

	switch strings.TrimSpace(cfg.Provider) {
	case "openai_compatible":
		if baseURL == "" {
			baseURL = defaultOpenAIBaseURL
		}
		return &OpenAICompatibleProvider{baseURL: baseURL, apiKey: cfg.APIKey, client: client}, nil
	case "anthropic":
		if baseURL == "" {
			baseURL = defaultAnthropicBaseURL
		}
		return &AnthropicProvider{baseURL: baseURL, apiKey: cfg.APIKey, client: client}, nil
	case "gemini":
		if baseURL == "" {
			baseURL = defaultGeminiBaseURL
		}
		return &GeminiProvider{baseURL: baseURL, apiKey: cfg.APIKey, client: client}, nil
	case "ollama":
		if baseURL == "" {
			baseURL = defaultOllamaBaseURL
		}
		return &OllamaProvider{baseURL: baseURL, apiKey: cfg.APIKey, client: client}, nil
	default:
		return nil, fmt.Errorf("unsupported llm provider %q", cfg.Provider)
	}
}

func newBoundedHTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = defaultHTTPTimeout
	}
	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: timeout,
		MaxIdleConns:          16,
		IdleConnTimeout:       60 * time.Second,
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}
}

func readBoundedBody(r io.Reader) ([]byte, error) {
	limited := io.LimitReader(r, maxResponseBodyBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}
	if len(data) > maxResponseBodyBytes {
		return nil, errors.New("upstream llm response exceeded size limit")
	}
	return data, nil
}

func formatUpstreamError(provider string, status int, body []byte) error {
	snippet := strings.TrimSpace(string(body))
	if len(snippet) > maxErrorSnippetBytes {
		snippet = snippet[:maxErrorSnippetBytes] + "..."
	}
	return fmt.Errorf("%s upstream HTTP %d: %s", provider, status, snippet)
}

func newJSONRequest(ctx context.Context, endpoint string, payload any) (*http.Request, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build http request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

func normalizedMaxTokens(maxTokens int) int {
	if maxTokens <= 0 {
		return defaultMaxTokensValue
	}
	return maxTokens
}

func ensureJSONObject(raw json.RawMessage) json.RawMessage {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return json.RawMessage(`{}`)
	}
	return trimmed
}
