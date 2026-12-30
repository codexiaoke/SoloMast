package llm

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	probeHTTPTimeout  = 10 * time.Second
	maxProbeBodyBytes = 64 << 10
)

// ProbeResult describes a non-destructive connectivity and latency check against
// an upstream LLM provider endpoint.
type ProbeResult struct {
	OK         bool
	StatusCode int
	LatencyMs  int64
	Message    string
}

// Probe performs a lightweight read-only metadata request against cfg.Provider
// to verify network reachability and authentication without consuming generation tokens.
func Probe(ctx context.Context, cfg ProviderConfig) (ProbeResult, error) {
	timeout := cfg.Timeout
	if timeout <= 0 || timeout > probeHTTPTimeout {
		timeout = probeHTTPTimeout
	}
	client := cfg.HTTPClient
	if client == nil {
		client = newBoundedHTTPClient(timeout)
	}

	endpoint, headers, err := resolveProbeTarget(cfg)
	if err != nil {
		return ProbeResult{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ProbeResult{}, fmt.Errorf("build probe request: %w", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	started := time.Now()
	resp, err := client.Do(req) //nolint:gosec // G704: endpoint is an administrator-configured LLM provider base URL
	latencyMs := max(time.Since(started).Milliseconds(), int64(1))
	if err != nil {
		return ProbeResult{
			OK:         false,
			StatusCode: 0,
			LatencyMs:  latencyMs,
			Message:    "Unable to reach upstream model endpoint.",
		}, nil
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxProbeBodyBytes))

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return ProbeResult{
			OK:         true,
			StatusCode: resp.StatusCode,
			LatencyMs:  latencyMs,
			Message:    "Model endpoint is reachable and authenticated.",
		}, nil
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return ProbeResult{
			OK:         false,
			StatusCode: resp.StatusCode,
			LatencyMs:  latencyMs,
			Message:    fmt.Sprintf("Upstream rejected credentials (HTTP %d).", resp.StatusCode),
		}, nil
	}
	return ProbeResult{
		OK:         false,
		StatusCode: resp.StatusCode,
		LatencyMs:  latencyMs,
		Message:    fmt.Sprintf("Upstream returned HTTP %d.", resp.StatusCode),
	}, nil
}

func resolveProbeTarget(cfg ProviderConfig) (string, map[string]string, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	headers := map[string]string{
		"Accept": "application/json",
	}

	switch strings.TrimSpace(cfg.Provider) {
	case "openai_compatible":
		if baseURL == "" {
			baseURL = defaultOpenAIBaseURL
		}
		if cfg.APIKey != "" {
			headers["Authorization"] = "Bearer " + cfg.APIKey
		}
		return baseURL + "/models", headers, nil

	case "anthropic":
		if baseURL == "" {
			baseURL = defaultAnthropicBaseURL
		}
		headers["anthropic-version"] = anthropicAPIVersion
		if cfg.APIKey != "" {
			headers["x-api-key"] = cfg.APIKey
		}
		return baseURL + "/v1/models", headers, nil

	case "gemini":
		if baseURL == "" {
			baseURL = defaultGeminiBaseURL
		}
		if cfg.APIKey != "" {
			// Always pass Gemini API keys via header instead of query string to prevent log leakage.
			headers["x-goog-api-key"] = cfg.APIKey
		}
		return baseURL + "/models", headers, nil

	case "ollama":
		if baseURL == "" {
			baseURL = defaultOllamaBaseURL
		}
		if cfg.APIKey != "" {
			headers["Authorization"] = "Bearer " + cfg.APIKey
		}
		return baseURL + "/api/tags", headers, nil

	default:
		return "", nil, fmt.Errorf("unsupported llm provider %q", cfg.Provider)
	}
}
