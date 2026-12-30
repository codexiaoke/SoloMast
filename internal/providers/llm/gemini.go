package llm

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const defaultGeminiBaseURL = "https://generativelanguage.googleapis.com"

// GeminiProvider implements the Google Gemini GenerateContent REST protocol.
type GeminiProvider struct {
	baseURL string
	apiKey  string
	client  *http.Client
}

// ProviderID identifies this protocol family.
func (p *GeminiProvider) ProviderID() string { return "gemini" }

type geminiRequest struct {
	SystemInstruction *geminiContent    `json:"systemInstruction,omitempty"`
	Contents          []geminiContent   `json:"contents"`
	Tools             []geminiToolGroup `json:"tools,omitempty"`
	GenerationConfig  *geminiGenConfig  `json:"generationConfig,omitempty"`
}

type geminiGenConfig struct {
	MaxOutputTokens int      `json:"maxOutputTokens,omitempty"`
	Temperature     *float64 `json:"temperature,omitempty"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text             string                  `json:"text,omitempty"`
	FunctionCall     *geminiFunctionCall     `json:"functionCall,omitempty"`
	FunctionResponse *geminiFunctionResponse `json:"functionResponse,omitempty"`
}

type geminiFunctionCall struct {
	Name string          `json:"name"`
	Args json.RawMessage `json:"args,omitempty"`
}

type geminiFunctionResponse struct {
	Name     string         `json:"name"`
	Response map[string]any `json:"response"`
}

type geminiToolGroup struct {
	FunctionDeclarations []geminiFunctionDecl `json:"functionDeclarations"`
}

type geminiFunctionDecl struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

type geminiResponse struct {
	Candidates []struct {
		FinishReason string        `json:"finishReason"`
		Content      geminiContent `json:"content"`
	} `json:"candidates"`
	UsageMetadata *struct {
		PromptTokenCount     int `json:"promptTokenCount"`
		CandidatesTokenCount int `json:"candidatesTokenCount"`
	} `json:"usageMetadata"`
}

// Complete invokes Gemini's generateContent or streamGenerateContent endpoint,
// authenticating via the x-goog-api-key header so keys never appear in request URLs.
func (p *GeminiProvider) Complete(ctx context.Context, req Request) (Response, error) {
	stream := req.Stream || req.OnDelta != nil
	sysInstr, contents := toGeminiContents(req.Messages)
	genCfg := &geminiGenConfig{MaxOutputTokens: normalizedMaxTokens(req.MaxTokens)}
	if req.Temperature > 0 {
		t := req.Temperature
		genCfg.Temperature = &t
	}
	payload := geminiRequest{
		SystemInstruction: sysInstr,
		Contents:          contents,
		Tools:             toGeminiTools(req.Tools),
		GenerationConfig:  genCfg,
	}

	modelPath := url.PathEscape(req.Model)
	action := ":generateContent"
	if stream {
		action = ":streamGenerateContent?alt=sse"
	}
	endpoint := fmt.Sprintf("%s/v1beta/models/%s%s", p.baseURL, modelPath, action)

	httpReq, err := newJSONRequest(ctx, endpoint, payload)
	if err != nil {
		return Response{}, err
	}
	if p.apiKey != "" {
		// Pass key via HTTP header rather than query string to keep access logs credential-free.
		httpReq.Header.Set("x-goog-api-key", p.apiKey)
	}

	resp, err := p.client.Do(httpReq) //nolint:gosec // G704: base URL is explicitly configured by workspace admin and validated as http(s)
	if err != nil {
		return Response{}, fmt.Errorf("gemini request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := readBoundedBody(resp.Body)
		return Response{}, formatUpstreamError(p.ProviderID(), resp.StatusCode, errBody)
	}

	if stream && strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
		return parseGeminiSSE(resp.Body, req.OnDelta)
	}
	return parseGeminiJSON(resp.Body, req.OnDelta)
}

func parseGeminiJSON(r io.Reader, onDelta DeltaFunc) (Response, error) {
	raw, err := readBoundedBody(r)
	if err != nil {
		return Response{}, err
	}
	var decoded geminiResponse
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return Response{}, fmt.Errorf("decode gemini response: %w", err)
	}
	var out Response
	var contentBuf strings.Builder
	applyGeminiChunk(&decoded, &out, &contentBuf, onDelta)
	out.Content = contentBuf.String()
	return out, nil
}

func parseGeminiSSE(r io.Reader, onDelta DeltaFunc) (Response, error) {
	var (
		out        Response
		contentBuf strings.Builder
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
		var chunk geminiResponse
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return Response{}, fmt.Errorf("decode gemini sse chunk: %w", err)
		}
		applyGeminiChunk(&chunk, &out, &contentBuf, onDelta)
	}
	if err := scanner.Err(); err != nil {
		return Response{}, fmt.Errorf("read gemini sse stream: %w", err)
	}
	out.Content = contentBuf.String()
	return out, nil
}

func applyGeminiChunk(chunk *geminiResponse, out *Response, contentBuf *strings.Builder, onDelta DeltaFunc) {
	if chunk.UsageMetadata != nil {
		out.InputTokens = chunk.UsageMetadata.PromptTokenCount
		out.OutputTokens = chunk.UsageMetadata.CandidatesTokenCount
	}
	if len(chunk.Candidates) == 0 {
		return
	}
	cand := chunk.Candidates[0]
	if cand.FinishReason != "" {
		out.FinishReason = cand.FinishReason
	}
	for _, part := range cand.Content.Parts {
		if part.Text != "" {
			contentBuf.WriteString(part.Text)
			if onDelta != nil {
				onDelta(part.Text)
			}
		}
		if part.FunctionCall != nil {
			callID := fmt.Sprintf("gemini_call_%d", len(out.ToolCalls)+1)
			out.ToolCalls = append(out.ToolCalls, ToolCall{
				ID:        callID,
				Name:      part.FunctionCall.Name,
				Arguments: ensureJSONObject(part.FunctionCall.Args),
			})
		}
	}
}

func toGeminiContents(msgs []Message) (*geminiContent, []geminiContent) {
	var sysParts []geminiPart
	contents := make([]geminiContent, 0, len(msgs))
	for _, m := range msgs {
		switch m.Role {
		case "system":
			if strings.TrimSpace(m.Content) != "" {
				sysParts = append(sysParts, geminiPart{Text: m.Content})
			}
		case "tool":
			contents = append(contents, geminiContent{
				Role: "user",
				Parts: []geminiPart{{
					FunctionResponse: &geminiFunctionResponse{
						Name:     m.ToolName,
						Response: map[string]any{"result": m.Content},
					},
				}},
			})
		case "assistant":
			parts := make([]geminiPart, 0, len(m.ToolCalls)+1)
			if m.Content != "" {
				parts = append(parts, geminiPart{Text: m.Content})
			}
			for _, tc := range m.ToolCalls {
				parts = append(parts, geminiPart{
					FunctionCall: &geminiFunctionCall{
						Name: tc.Name,
						Args: ensureJSONObject(tc.Arguments),
					},
				})
			}
			contents = append(contents, geminiContent{Role: "model", Parts: parts})
		default:
			contents = append(contents, geminiContent{
				Role:  "user",
				Parts: []geminiPart{{Text: m.Content}},
			})
		}
	}
	var sysInstr *geminiContent
	if len(sysParts) > 0 {
		sysInstr = &geminiContent{Parts: sysParts}
	}
	return sysInstr, contents
}

func toGeminiTools(tools []ToolDefinition) []geminiToolGroup {
	if len(tools) == 0 {
		return nil
	}
	decls := make([]geminiFunctionDecl, 0, len(tools))
	for _, t := range tools {
		decls = append(decls, geminiFunctionDecl{
			Name:        t.Name,
			Description: t.Description,
			Parameters:  t.InputSchema,
		})
	}
	return []geminiToolGroup{{FunctionDeclarations: decls}}
}
