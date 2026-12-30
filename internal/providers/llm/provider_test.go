package llm_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"solomast/internal/providers/llm"
)

func TestOpenAICompatibleStreamingAndToolCalls(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-openai-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Hello \"}}]}\n\n")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"world\",\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"type\":\"function\",\"function\":{\"name\":\"web_search\",\"arguments\":\"{\\\"query\\\":\\\"solomast\\\"}\"}}]},\"finish_reason\":\"tool_calls\"}]}\n\n")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":120,\"completion_tokens\":35}}\n\n")
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	provider, err := llm.NewProvider(llm.ProviderConfig{
		Provider:   "openai_compatible",
		BaseURL:    srv.URL,
		APIKey:     "test-openai-key",
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatalf("NewProvider openai: %v", err)
	}

	var streamed strings.Builder
	resp, err := provider.Complete(t.Context(), llm.Request{
		Model:    "gpt-4.1-mini",
		Messages: []llm.Message{{Role: "user", Content: "search"}},
		Stream:   true,
		OnDelta:  func(d string) { streamed.WriteString(d) },
	})
	if err != nil {
		t.Fatalf("Complete openai: %v", err)
	}
	if resp.Content != "Hello world" || streamed.String() != "Hello world" {
		t.Fatalf("content=%q streamed=%q, want 'Hello world'", resp.Content, streamed.String())
	}
	if resp.InputTokens != 120 || resp.OutputTokens != 35 || len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "web_search" {
		t.Fatalf("unexpected openai response: %+v", resp)
	}
}

func TestAnthropicStreamingAndToolUse(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "test-ant-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"type\":\"message_start\",\"message\":{\"usage\":{\"input_tokens\":88}}}\n\n")
		_, _ = fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Analyzing...\"}}\n\n")
		_, _ = fmt.Fprint(w, "data: {\"type\":\"content_block_start\",\"index\":1,\"content_block\":{\"type\":\"tool_use\",\"id\":\"toolu_1\",\"name\":\"read_idea\"}}\n\n")
		_, _ = fmt.Fprint(w, "data: {\"type\":\"content_block_delta\",\"index\":1,\"delta\":{\"type\":\"input_json_delta\",\"partial_json\":\"{\\\"ideaId\\\":\\\"idea_1\\\"}\"}}\n\n")
		_, _ = fmt.Fprint(w, "data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"tool_use\"},\"usage\":{\"output_tokens\":42}}\n\n")
	}))
	defer srv.Close()

	provider, err := llm.NewProvider(llm.ProviderConfig{
		Provider:   "anthropic",
		BaseURL:    srv.URL,
		APIKey:     "test-ant-key",
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatalf("NewProvider anthropic: %v", err)
	}

	var streamed strings.Builder
	resp, err := provider.Complete(t.Context(), llm.Request{
		Model:    "claude-sonnet-4",
		Messages: []llm.Message{{Role: "system", Content: "be helpful"}, {Role: "user", Content: "check idea"}},
		Stream:   true,
		OnDelta:  func(d string) { streamed.WriteString(d) },
	})
	if err != nil {
		t.Fatalf("Complete anthropic: %v", err)
	}
	if resp.Content != "Analyzing..." || streamed.String() != "Analyzing..." {
		t.Fatalf("unexpected content=%q streamed=%q", resp.Content, streamed.String())
	}
	if resp.InputTokens != 88 || resp.OutputTokens != 42 || len(resp.ToolCalls) != 1 || resp.ToolCalls[0].Name != "read_idea" {
		t.Fatalf("unexpected anthropic response: %+v", resp)
	}
}

func TestGeminiHeaderAuthStreamingAndFunctionCall(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-goog-api-key") != "test-gemini-key" {
			http.Error(w, "missing key header", http.StatusUnauthorized)
			return
		}
		if strings.Contains(r.URL.RawQuery, "test-gemini-key") {
			http.Error(w, "api key must not be sent in query string", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"Gemini finding\"}]}}]}\n\n")
		_, _ = fmt.Fprint(w, "data: {\"candidates\":[{\"finishReason\":\"STOP\",\"content\":{\"parts\":[{\"functionCall\":{\"name\":\"web_search\",\"args\":{\"query\":\"go runner\"}}}]}}],\"usageMetadata\":{\"promptTokenCount\":64,\"candidatesTokenCount\":19}}\n\n")
	}))
	defer srv.Close()

	provider, err := llm.NewProvider(llm.ProviderConfig{
		Provider:   "gemini",
		BaseURL:    srv.URL,
		APIKey:     "test-gemini-key",
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatalf("NewProvider gemini: %v", err)
	}

	resp, err := provider.Complete(t.Context(), llm.Request{
		Model:    "gemini-2.5-flash",
		Messages: []llm.Message{{Role: "user", Content: "research"}},
		Stream:   true,
	})
	if err != nil {
		t.Fatalf("Complete gemini: %v", err)
	}
	if resp.Content != "Gemini finding" || resp.InputTokens != 64 || resp.OutputTokens != 19 || len(resp.ToolCalls) != 1 {
		t.Fatalf("unexpected gemini response: %+v", resp)
	}
}

func TestOllamaNDJSONStreaming(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/x-ndjson")
		_, _ = fmt.Fprintln(w, `{"message":{"role":"assistant","content":"Local "},"done":false}`)
		_, _ = fmt.Fprintln(w, `{"message":{"role":"assistant","content":"summary"},"done":true,"done_reason":"stop","prompt_eval_count":50,"eval_count":15}`)
	}))
	defer srv.Close()

	provider, err := llm.NewProvider(llm.ProviderConfig{
		Provider:   "ollama",
		BaseURL:    srv.URL,
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatalf("NewProvider ollama: %v", err)
	}

	var streamed strings.Builder
	resp, err := provider.Complete(t.Context(), llm.Request{
		Model:    "qwen2.5:14b",
		Messages: []llm.Message{{Role: "user", Content: "summarize"}},
		Stream:   true,
		OnDelta:  func(d string) { streamed.WriteString(d) },
	})
	if err != nil {
		t.Fatalf("Complete ollama: %v", err)
	}
	if resp.Content != "Local summary" || streamed.String() != "Local summary" || resp.InputTokens != 50 || resp.OutputTokens != 15 {
		t.Fatalf("unexpected ollama response: %+v", resp)
	}
}
