// Package llm defines the unified model provider interface used by SoloMast's
// native Go lightweight cloud Agent Harness (OpenAI-compatible, Anthropic, Gemini, Ollama).
package llm

import "context"

// Message represents a single conversation turn sent to or returned from a model.
type Message struct {
	Role    string
	Content string
}

// Request encapsulates a manually selected model invocation with explicit limits.
type Request struct {
	Model       string
	Messages    []Message
	MaxTokens   int
	Temperature float64
}

// Response captures model output and token accounting metadata.
type Response struct {
	Content      string
	InputTokens  int
	OutputTokens int
	FinishReason string
}

// Provider abstracts upstream LLM HTTP protocols without holding credential storage.
type Provider interface {
	ProviderID() string
	Complete(ctx context.Context, req Request) (Response, error)
}
