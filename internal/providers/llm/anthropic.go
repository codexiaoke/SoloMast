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

const (
	defaultAnthropicBaseURL = "https://api.anthropic.com"
	anthropicAPIVersion     = "2023-06-01"
)

// AnthropicProvider implements the Anthropic Messages API protocol.
type AnthropicProvider struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

// ProviderID identifies this protocol family.
func (p *AnthropicProvider) ProviderID() string { return "anthropic" }

type anthropicRequest struct {
	Model       string             `json:"model"`
	System      string             `json:"system,omitempty"`
	Messages    []anthropicMessage `json:"messages"`
	Tools       []anthropicTool    `json:"tools,omitempty"`
	MaxTokens   int                `json:"max_tokens"`
	Temperature *float64           `json:"temperature,omitempty"`
	Stream      bool               `json:"stream,omitempty"`
}

type anthropicMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type anthropicBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
	Content   string          `json:"content,omitempty"`
}

type anthropicTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	InputSchema map[string]any `json:"input_schema"`
}

type anthropicResponse struct {
	StopReason string           `json:"stop_reason"`
	Content    []anthropicBlock `json:"content"`
	Usage      struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
}

type anthropicSSEEvent struct {
	Type         string          `json:"type"`
	Index        int             `json:"index"`
	ContentBlock *anthropicBlock `json:"content_block,omitempty"`
	Message      *struct {
		Usage struct {
			InputTokens int `json:"input_tokens"`
		} `json:"usage"`
	} `json:"message,omitempty"`
	Delta *struct {
		Type        string `json:"type"`
		Text        string `json:"text"`
		PartialJSON string `json:"partial_json"`
		StopReason  string `json:"stop_reason"`
	} `json:"delta,omitempty"`
	Usage *struct {
		OutputTokens int `json:"output_tokens"`
	} `json:"usage,omitempty"`
}

// Complete invokes /v1/messages with streaming SSE when requested.
func (p *AnthropicProvider) Complete(ctx context.Context, req Request) (Response, error) {
	stream := req.Stream || req.OnDelta != nil
	systemPrompt, messages := toAnthropicMessages(req.Messages)
	payload := anthropicRequest{
		Model:     req.Model,
		System:    systemPrompt,
		Messages:  messages,
		Tools:     toAnthropicTools(req.Tools),
		MaxTokens: normalizedMaxTokens(req.MaxTokens),
		Stream:    stream,
	}
	if req.Temperature > 0 {
		t := req.Temperature
		payload.Temperature = &t
	}

	endpoint := p.baseURL + "/v1/messages"
	if strings.HasSuffix(p.baseURL, "/v1") {
		endpoint = p.baseURL + "/messages"
	} else if strings.HasSuffix(p.baseURL, "/messages") {
		endpoint = p.baseURL
	}

	httpReq, err := newJSONRequest(ctx, endpoint, payload)
	if err != nil {
		return Response{}, err
	}
	httpReq.Header.Set("anthropic-version", anthropicAPIVersion)
	if p.apiKey != "" {
		httpReq.Header.Set("x-api-key", p.apiKey)
	}

	resp, err := p.client.Do(httpReq) //nolint:gosec // G704: base URL is explicitly configured by workspace admin and validated as http(s)
	if err != nil {
		return Response{}, fmt.Errorf("anthropic request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := readBoundedBody(resp.Body)
		return Response{}, formatUpstreamError(p.ProviderID(), resp.StatusCode, errBody)
	}

	if stream && strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		return parseAnthropicSSE(resp.Body, req.OnDelta)
	}
	return parseAnthropicJSON(resp.Body, req.OnDelta)
}

func parseAnthropicJSON(r io.Reader, onDelta DeltaFunc) (Response, error) {
	raw, err := readBoundedBody(r)
	if err != nil {
		return Response{}, err
	}
	var decoded anthropicResponse
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return Response{}, fmt.Errorf("decode anthropic response: %w", err)
	}
	var contentBuf strings.Builder
	out := Response{
		InputTokens:  decoded.Usage.InputTokens,
		OutputTokens: decoded.Usage.OutputTokens,
		FinishReason: decoded.StopReason,
	}
	for _, blk := range decoded.Content {
		switch blk.Type {
		case "text":
			contentBuf.WriteString(blk.Text)
			if onDelta != nil && blk.Text != "" {
				onDelta(blk.Text)
			}
		case "tool_use":
			out.ToolCalls = append(out.ToolCalls, ToolCall{
				ID:        blk.ID,
				Name:      blk.Name,
				Arguments: ensureJSONObject(blk.Input),
			})
		}
	}
	out.Content = contentBuf.String()
	return out, nil
}

func parseAnthropicSSE(r io.Reader, onDelta DeltaFunc) (Response, error) {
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
		if data == "" {
			continue
		}
		var ev anthropicSSEEvent
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			return Response{}, fmt.Errorf("decode anthropic sse chunk: %w", err)
		}
		switch ev.Type {
		case "message_start":
			if ev.Message != nil {
				out.InputTokens = ev.Message.Usage.InputTokens
			}
		case "content_block_start":
			if ev.ContentBlock != nil && ev.ContentBlock.Type == "tool_use" {
				toolMap[ev.Index] = &ToolCall{
					ID:   ev.ContentBlock.ID,
					Name: ev.ContentBlock.Name,
				}
				argBufs[ev.Index] = &strings.Builder{}
			}
		case "content_block_delta":
			if ev.Delta == nil {
				continue
			}
			if ev.Delta.Type == "text_delta" && ev.Delta.Text != "" {
				contentBuf.WriteString(ev.Delta.Text)
				if onDelta != nil {
					onDelta(ev.Delta.Text)
				}
			}
			if ev.Delta.Type == "input_json_delta" {
				if b, ok := argBufs[ev.Index]; ok {
					b.WriteString(ev.Delta.PartialJSON)
				}
			}
		case "message_delta":
			if ev.Delta != nil && ev.Delta.StopReason != "" {
				out.FinishReason = ev.Delta.StopReason
			}
			if ev.Usage != nil {
				out.OutputTokens = ev.Usage.OutputTokens
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return Response{}, fmt.Errorf("read anthropic sse stream: %w", err)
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

func toAnthropicMessages(msgs []Message) (string, []anthropicMessage) {
	var systemParts []string
	out := make([]anthropicMessage, 0, len(msgs))
	for _, m := range msgs {
		switch m.Role {
		case "system":
			if strings.TrimSpace(m.Content) != "" {
				systemParts = append(systemParts, m.Content)
			}
		case "tool":
			out = append(out, anthropicMessage{
				Role: "user",
				Content: []anthropicBlock{{
					Type:      "tool_result",
					ToolUseID: m.ToolCallID,
					Content:   m.Content,
				}},
			})
		case "assistant":
			if len(m.ToolCalls) == 0 {
				out = append(out, anthropicMessage{Role: "assistant", Content: m.Content})
				continue
			}
			blocks := make([]anthropicBlock, 0, len(m.ToolCalls)+1)
			if m.Content != "" {
				blocks = append(blocks, anthropicBlock{Type: "text", Text: m.Content})
			}
			for _, tc := range m.ToolCalls {
				blocks = append(blocks, anthropicBlock{
					Type:  "tool_use",
					ID:    tc.ID,
					Name:  tc.Name,
					Input: ensureJSONObject(tc.Arguments),
				})
			}
			out = append(out, anthropicMessage{Role: "assistant", Content: blocks})
		default:
			out = append(out, anthropicMessage{Role: "user", Content: m.Content})
		}
	}
	return strings.Join(systemParts, "\n\n"), out
}

func toAnthropicTools(tools []ToolDefinition) []anthropicTool {
	if len(tools) == 0 {
		return nil
	}
	out := make([]anthropicTool, 0, len(tools))
	for _, t := range tools {
		schema := t.InputSchema
		if schema == nil {
			schema = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		out = append(out, anthropicTool{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: schema,
		})
	}
	return out
}
