package llm

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const defaultOllamaBaseURL = "http://127.0.0.1:11434"

// OllamaProvider implements the local/remote Ollama /api/chat protocol.
type OllamaProvider struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

// ProviderID identifies this protocol family.
func (p *OllamaProvider) ProviderID() string { return "ollama" }

type ollamaRequest struct {
	Model    string          `json:"model"`
	Messages []ollamaMessage `json:"messages"`
	Tools    []openAITool    `json:"tools,omitempty"`
	Stream   bool            `json:"stream"`
	Options  map[string]any  `json:"options,omitempty"`
}

type ollamaMessage struct {
	Role      string           `json:"role"`
	Content   string           `json:"content"`
	ToolCalls []ollamaToolCall `json:"tool_calls,omitempty"`
}

type ollamaToolCall struct {
	Function struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
}

type ollamaChunk struct {
	Message         ollamaMessage `json:"message"`
	Done            bool          `json:"done"`
	DoneReason      string        `json:"done_reason"`
	PromptEvalCount int           `json:"prompt_eval_count"`
	EvalCount       int           `json:"eval_count"`
}

// Complete invokes /api/chat with NDJSON streaming when requested.
func (p *OllamaProvider) Complete(ctx context.Context, req Request) (Response, error) {
	stream := req.Stream || req.OnDelta != nil
	opts := map[string]any{
		"num_predict": normalizedMaxTokens(req.MaxTokens),
	}
	if req.Temperature > 0 {
		opts["temperature"] = req.Temperature
	}
	payload := ollamaRequest{
		Model:    req.Model,
		Messages: toOllamaMessages(req.Messages),
		Tools:    toOpenAITools(req.Tools),
		Stream:   stream,
		Options:  opts,
	}

	endpoint := p.baseURL + "/api/chat"
	if strings.HasSuffix(p.baseURL, "/api/chat") {
		endpoint = p.baseURL
	}

	httpReq, err := newJSONRequest(ctx, endpoint, payload)
	if err != nil {
		return Response{}, err
	}
	if p.apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	}

	resp, err := p.client.Do(httpReq) //nolint:gosec // G704: base URL is explicitly configured by workspace admin and validated as http(s)
	if err != nil {
		return Response{}, fmt.Errorf("ollama request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := readBoundedBody(resp.Body)
		return Response{}, formatUpstreamError(p.ProviderID(), resp.StatusCode, errBody)
	}

	if stream {
		return parseOllamaNDJSON(resp.Body, req.OnDelta)
	}
	return parseOllamaJSON(resp.Body, req.OnDelta)
}

func parseOllamaJSON(r io.Reader, onDelta DeltaFunc) (Response, error) {
	raw, err := readBoundedBody(r)
	if err != nil {
		return Response{}, err
	}
	var chunk ollamaChunk
	if err := json.Unmarshal(raw, &chunk); err != nil {
		return Response{}, fmt.Errorf("decode ollama response: %w", err)
	}
	out := Response{
		Content:      chunk.Message.Content,
		InputTokens:  chunk.PromptEvalCount,
		OutputTokens: chunk.EvalCount,
		FinishReason: chunk.DoneReason,
	}
	if onDelta != nil && out.Content != "" {
		onDelta(out.Content)
	}
	for i, tc := range chunk.Message.ToolCalls {
		out.ToolCalls = append(out.ToolCalls, ToolCall{
			ID:        fmt.Sprintf("ollama_call_%d", i+1),
			Name:      tc.Function.Name,
			Arguments: ensureJSONObject(tc.Function.Arguments),
		})
	}
	return out, nil
}

func parseOllamaNDJSON(r io.Reader, onDelta DeltaFunc) (Response, error) {
	var (
		out        Response
		contentBuf strings.Builder
	)
	scanner := bufio.NewScanner(io.LimitReader(r, maxResponseBodyBytes))
	scanner.Buffer(make([]byte, 0, 64*1024), 512*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var chunk ollamaChunk
		if err := json.Unmarshal([]byte(line), &chunk); err != nil {
			return Response{}, fmt.Errorf("decode ollama ndjson chunk: %w", err)
		}
		if chunk.Message.Content != "" {
			contentBuf.WriteString(chunk.Message.Content)
			if onDelta != nil {
				onDelta(chunk.Message.Content)
			}
		}
		for _, tc := range chunk.Message.ToolCalls {
			out.ToolCalls = append(out.ToolCalls, ToolCall{
				ID:        fmt.Sprintf("ollama_call_%d", len(out.ToolCalls)+1),
				Name:      tc.Function.Name,
				Arguments: ensureJSONObject(tc.Function.Arguments),
			})
		}
		if chunk.Done {
			out.InputTokens = chunk.PromptEvalCount
			out.OutputTokens = chunk.EvalCount
			out.FinishReason = chunk.DoneReason
		}
	}
	if err := scanner.Err(); err != nil {
		return Response{}, fmt.Errorf("read ollama ndjson stream: %w", err)
	}
	out.Content = contentBuf.String()
	return out, nil
}

func toOllamaMessages(msgs []Message) []ollamaMessage {
	out := make([]ollamaMessage, 0, len(msgs))
	for _, m := range msgs {
		om := ollamaMessage{
			Role:    m.Role,
			Content: m.Content,
		}
		for _, tc := range m.ToolCalls {
			var otc ollamaToolCall
			otc.Function.Name = tc.Name
			otc.Function.Arguments = ensureJSONObject(tc.Arguments)
			om.ToolCalls = append(om.ToolCalls, otc)
		}
		out = append(out, om)
	}
	return out
}
