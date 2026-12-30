package llm

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
)

const defaultOpenAIBaseURL = "https://api.openai.com/v1"

// OpenAICompatibleProvider implements the OpenAI Chat Completions protocol.
type OpenAICompatibleProvider struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

// ProviderID identifies this protocol family.
func (p *OpenAICompatibleProvider) ProviderID() string { return "openai_compatible" }

type openAIRequest struct {
	Model         string             `json:"model"`
	Messages      []openAIMessage    `json:"messages"`
	Tools         []openAITool       `json:"tools,omitempty"`
	MaxTokens     int                `json:"max_tokens,omitempty"`
	Temperature   *float64           `json:"temperature,omitempty"`
	Stream        bool               `json:"stream,omitempty"`
	StreamOptions *openAIStreamOpts  `json:"stream_options,omitempty"`
}

type openAIStreamOpts struct {
	IncludeUsage bool `json:"include_usage"`
}

type openAIMessage struct {
	Role       string           `json:"role"`
	Content    any              `json:"content"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
	ToolCalls  []openAIToolCall `json:"tool_calls,omitempty"`
}

type openAITool struct {
	Type     string             `json:"type"`
	Function openAIToolFunction `json:"function"`
}

type openAIToolFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

type openAIToolCall struct {
	Index    int                    `json:"index,omitempty"`
	ID       string                 `json:"id,omitempty"`
	Type     string                 `json:"type,omitempty"`
	Function openAIToolCallFunction `json:"function"`
}

type openAIToolCallFunction struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"`
}

type openAIResponse struct {
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content   string           `json:"content"`
			ToolCalls []openAIToolCall `json:"tool_calls"`
		} `json:"message"`
		Delta struct {
			Content   string           `json:"content"`
			ToolCalls []openAIToolCall `json:"tool_calls"`
		} `json:"delta"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

// Complete invokes /chat/completions using streaming SSE when req.Stream or req.OnDelta is set.
func (p *OpenAICompatibleProvider) Complete(ctx context.Context, req Request) (Response, error) {
	stream := req.Stream || req.OnDelta != nil
	payload := openAIRequest{
		Model:     req.Model,
		Messages:  toOpenAIMessages(req.Messages),
		Tools:     toOpenAITools(req.Tools),
		MaxTokens: normalizedMaxTokens(req.MaxTokens),
		Stream:    stream,
	}
	if req.Temperature > 0 {
		t := req.Temperature
		payload.Temperature = &t
	}
	if stream {
		payload.StreamOptions = &openAIStreamOpts{IncludeUsage: true}
	}

	endpoint := p.baseURL + "/chat/completions"
	if !strings.HasSuffix(p.baseURL, "/v1") && !strings.Contains(p.baseURL, "/chat/completions") {
		endpoint = p.baseURL + "/v1/chat/completions"
	} else if strings.HasSuffix(p.baseURL, "/chat/completions") {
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
		return Response{}, fmt.Errorf("openai_compatible request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := readBoundedBody(resp.Body)
		return Response{}, formatUpstreamError(p.ProviderID(), resp.StatusCode, errBody)
	}

	if stream && strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		return parseOpenAISSE(resp.Body, req.OnDelta)
	}
	return parseOpenAIJSON(resp.Body, req.OnDelta)
}

func parseOpenAIJSON(r io.Reader, onDelta DeltaFunc) (Response, error) {
	raw, err := readBoundedBody(r)
	if err != nil {
		return Response{}, err
	}
	var decoded openAIResponse
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return Response{}, fmt.Errorf("decode openai response: %w", err)
	}
	out := Response{}
	if decoded.Usage != nil {
		out.InputTokens = decoded.Usage.PromptTokens
		out.OutputTokens = decoded.Usage.CompletionTokens
	}
	if len(decoded.Choices) > 0 {
		choice := decoded.Choices[0]
		out.Content = choice.Message.Content
		out.FinishReason = choice.FinishReason
		if onDelta != nil && out.Content != "" {
			onDelta(out.Content)
		}
		for _, tc := range choice.Message.ToolCalls {
			out.ToolCalls = append(out.ToolCalls, ToolCall{
				ID:        tc.ID,
				Name:      tc.Function.Name,
				Arguments: ensureJSONObject(json.RawMessage(tc.Function.Arguments)),
			})
		}
	}
	return out, nil
}

func parseOpenAISSE(r io.Reader, onDelta DeltaFunc) (Response, error) {
	var (
		contentBuf strings.Builder
		out        Response
		toolMap    = make(map[int]*ToolCall)
		argBufs    = make(map[int]*strings.Builder)
	)

	scanner := bufio.NewScanner(io.LimitReader(r, maxResponseBodyBytes))
	scanner.Buffer(make([]byte, 0, 64*1024), 512*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		data, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue
		}
		data = strings.TrimSpace(data)
		if data == "" || data == "[DONE]" {
			continue
		}
		var chunk openAIResponse
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return Response{}, fmt.Errorf("decode openai sse chunk: %w", err)
		}
		if chunk.Usage != nil {
			out.InputTokens = chunk.Usage.PromptTokens
			out.OutputTokens = chunk.Usage.CompletionTokens
		}
		if len(chunk.Choices) == 0 {
			continue
		}
		choice := chunk.Choices[0]
		if choice.FinishReason != "" {
			out.FinishReason = choice.FinishReason
		}
		if choice.Delta.Content != "" {
			contentBuf.WriteString(choice.Delta.Content)
			if onDelta != nil {
				onDelta(choice.Delta.Content)
			}
		}
		for _, tc := range choice.Delta.ToolCalls {
			entry, exists := toolMap[tc.Index]
			if !exists {
				entry = &ToolCall{}
				toolMap[tc.Index] = entry
				argBufs[tc.Index] = &strings.Builder{}
			}
			if tc.ID != "" {
				entry.ID = tc.ID
			}
			if tc.Function.Name != "" {
				entry.Name = tc.Function.Name
			}
			if tc.Function.Arguments != "" {
				argBufs[tc.Index].WriteString(tc.Function.Arguments)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return Response{}, fmt.Errorf("read openai sse stream: %w", err)
	}

	out.Content = contentBuf.String()
	indices := make([]int, 0, len(toolMap))
	for idx := range toolMap {
		indices = append(indices, idx)
	}
	sort.Ints(indices)
	for _, idx := range indices {
		tc := toolMap[idx]
		tc.Arguments = ensureJSONObject(json.RawMessage(argBufs[idx].String()))
		out.ToolCalls = append(out.ToolCalls, *tc)
	}
	return out, nil
}

func toOpenAIMessages(msgs []Message) []openAIMessage {
	out := make([]openAIMessage, 0, len(msgs))
	for _, m := range msgs {
		om := openAIMessage{
			Role:       m.Role,
			Content:    m.Content,
			ToolCallID: m.ToolCallID,
		}
		for _, tc := range m.ToolCalls {
			om.ToolCalls = append(om.ToolCalls, openAIToolCall{
				ID:   tc.ID,
				Type: "function",
				Function: openAIToolCallFunction{
					Name:      tc.Name,
					Arguments: string(ensureJSONObject(tc.Arguments)),
				},
			})
		}
		out = append(out, om)
	}
	return out
}

func toOpenAITools(tools []ToolDefinition) []openAITool {
	if len(tools) == 0 {
		return nil
	}
	out := make([]openAITool, 0, len(tools))
	for _, t := range tools {
		out = append(out, openAITool{
			Type: "function",
			Function: openAIToolFunction{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.InputSchema,
			},
		})
	}
	return out
}
