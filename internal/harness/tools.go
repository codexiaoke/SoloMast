package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"solomast/internal/platform/id"
	"solomast/internal/providers/llm"
)

const (
	toolWebSearch          = "web_search"
	toolReadIdea           = "read_idea"
	toolReadProject        = "read_project"
	toolSaveResearchReport = "save_research_report"

	maxWebSearchQueryLen = 200
	maxWebSearchResults  = 8
	publicSearchTimeout  = 10 * time.Second
	maxSearchBodyBytes   = 1 << 20 // 1 MiB
)

var secretPattern = regexp.MustCompile(`(?i)(sk-[a-z0-9_-]{8,}|ghp_[a-z0-9]{12,}|bearer\s+[a-z0-9._-]{12,}|password\s*[:=]\s*\S+|api[_-]?key\s*[:=]\s*\S+)`)

type toolExecContext struct {
	WorkspaceID id.WorkspaceID
	ActorID     id.UserID
	SessionID   id.ConversationID
	ModelID     id.ModelID
	IdeaID      id.IdeaID
	ProjectID   id.ProjectID
	TaskID      id.TaskID
	OperationID id.OperationID
	Mode        ResearchMode
	Topic       string
	Question    string
	AllowReport bool
}

type toolExecState struct {
	gatheredSources []ResearchSource
	seenURLs        map[string]struct{}
	savedReport     *ResearchReport
}

func newToolExecState() *toolExecState {
	return &toolExecState{
		seenURLs: make(map[string]struct{}),
	}
}

func (st *toolExecState) addSources(sources []ResearchSource) {
	for _, src := range sources {
		key := strings.TrimSpace(src.URL)
		if key == "" {
			continue
		}
		if _, dup := st.seenURLs[key]; dup {
			continue
		}
		st.seenURLs[key] = struct{}{}
		st.gatheredSources = append(st.gatheredSources, src)
	}
}

// restrictedToolDefinitions returns ONLY read-only context/search tools and
// controlled draft report saving. Terminal, shell, deployment, and server config
// mutation tools are intentionally absent from the cloud Harness gateway.
func restrictedToolDefinitions(allowReport bool) []llm.ToolDefinition {
	defs := []llm.ToolDefinition{
		{
			Name:        toolWebSearch,
			Description: "Search public web information using non-sensitive public keywords.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":      map[string]any{"type": "string", "description": "Public search keywords (never include private credentials or secrets)."},
					"maxResults": map[string]any{"type": "integer", "minimum": 1, "maximum": 8},
				},
				"required": []string{"query"},
			},
		},
		{
			Name:        toolReadIdea,
			Description: "Read an authorized idea from the current workspace.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"ideaId": map[string]any{"type": "string", "description": "Idea TypeID (idea_...)."},
				},
				"required": []string{"ideaId"},
			},
		},
		{
			Name:        toolReadProject,
			Description: "Read an authorized project overview from the current workspace.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"projectId": map[string]any{"type": "string", "description": "Project TypeID (prj_...)."},
				},
				"required": []string{"projectId"},
			},
		},
	}

	if allowReport {
		defs = append(defs, llm.ToolDefinition{
			Name:        toolSaveResearchReport,
			Description: "Save the cited Markdown research report draft back to the target idea.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"summary":       map[string]any{"type": "string"},
					"markdownBody":  map[string]any{"type": "string"},
					"openQuestions": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					"sources": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"title":   map[string]any{"type": "string"},
								"url":     map[string]any{"type": "string"},
								"snippet": map[string]any{"type": "string"},
							},
							"required": []string{"title", "url"},
						},
					},
				},
				"required": []string{"summary", "markdownBody"},
			},
		})
	}
	return defs
}

// executeToolCall enforces per-call workspace authorization, input/output
// sanitization, and strict read-only capability boundaries.
func (s *Service) executeToolCall(
	ctx context.Context,
	execCtx toolExecContext,
	state *toolExecState,
	call llm.ToolCall,
) (string, error) {
	switch call.Name {
	case toolWebSearch:
		// Re-check workspace read access before every tool invocation so revoked members stop immediately.
		if err := s.access.CanReadWorkspace(ctx, execCtx.ActorID, execCtx.WorkspaceID); err != nil {
			return marshalToolResult(map[string]any{"error": "permission_denied", "message": "Workspace access has been revoked."}), err
		}
		return s.execWebSearchTool(ctx, state, call.Arguments)

	case toolReadIdea:
		if err := s.access.CanReadWorkspace(ctx, execCtx.ActorID, execCtx.WorkspaceID); err != nil {
			return marshalToolResult(map[string]any{"error": "permission_denied", "message": "Workspace access has been revoked."}), err
		}
		return s.execReadIdeaTool(ctx, execCtx, call.Arguments), nil

	case toolReadProject:
		if err := s.access.CanReadWorkspace(ctx, execCtx.ActorID, execCtx.WorkspaceID); err != nil {
			return marshalToolResult(map[string]any{"error": "permission_denied", "message": "Workspace access has been revoked."}), err
		}
		return s.execReadProjectTool(ctx, execCtx, call.Arguments), nil

	case toolSaveResearchReport:
		if !execCtx.AllowReport || execCtx.IdeaID.IsZero() {
			return marshalToolResult(map[string]any{
				"error":   "tool_not_allowed",
				"message": "Saving an idea research report is only available inside an idea research run.",
			}), nil
		}
		if err := s.access.CanWriteWorkspace(ctx, execCtx.ActorID, execCtx.WorkspaceID); err != nil {
			return marshalToolResult(map[string]any{"error": "permission_denied", "message": "Workspace write access has been revoked."}), err
		}
		return s.execSaveReportTool(ctx, execCtx, state, call.Arguments)

	default:
		// Cloud Harness has zero terminal, deployment, or config mutation capability.
		return marshalToolResult(map[string]any{
			"error":   "tool_not_supported",
			"message": fmt.Sprintf("Tool %q is not available in the read-only cloud Harness. Provide an actionable recommendation to the user instead.", call.Name),
		}), nil
	}
}

func (s *Service) execWebSearchTool(ctx context.Context, state *toolExecState, rawArgs json.RawMessage) (string, error) {
	var args struct {
		Query      string `json:"query"`
		MaxResults int    `json:"maxResults"`
	}
	if !unmarshalToolArgs(rawArgs, &args) {
		return marshalToolResult(map[string]any{"error": "invalid_arguments", "message": "query must be a valid string"}), nil
	}
	query := sanitizeTextForLLM(strings.TrimSpace(args.Query))
	if query == "" {
		return marshalToolResult(map[string]any{"error": "invalid_arguments", "message": "query is required"}), nil
	}
	if len(query) > maxWebSearchQueryLen {
		query = query[:maxWebSearchQueryLen]
	}
	maxRes := args.MaxResults
	if maxRes <= 0 || maxRes > maxWebSearchResults {
		maxRes = 5
	}
	if s.searcher == nil {
		return marshalToolResult(map[string]any{"results": []ResearchSource{}}), nil
	}

	results, err := s.searcher.Search(ctx, query, maxRes)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return "", err
		}
		return marshalToolResult(map[string]any{"error": "search_unavailable", "message": "Public web search failed; note this limitation in openQuestions."}), nil
	}

	sanitized := make([]ResearchSource, 0, len(results))
	for _, r := range results {
		sanitized = append(sanitized, ResearchSource{
			Title:   sanitizeTextForLLM(r.Title),
			URL:     strings.TrimSpace(r.URL),
			Snippet: sanitizeTextForLLM(r.Snippet),
		})
	}
	state.addSources(sanitized)
	return marshalToolResult(map[string]any{"results": sanitized}), nil
}

func (s *Service) execReadIdeaTool(ctx context.Context, execCtx toolExecContext, rawArgs json.RawMessage) string {
	if s.ideas == nil {
		return marshalToolResult(map[string]any{"error": "unavailable", "message": "Idea reader is not configured."})
	}
	var args struct {
		IdeaID string `json:"ideaId"`
	}
	if !unmarshalToolArgs(rawArgs, &args) {
		return marshalToolResult(map[string]any{"error": "invalid_arguments", "message": "ideaId is required"})
	}
	ideaID, err := id.ParseIdea(strings.TrimSpace(args.IdeaID))
	if err != nil {
		return marshalToolResult(map[string]any{"error": "invalid_idea_id", "message": "Invalid ideaId format."})
	}
	snap, err := s.ideas.ReadIdeaForHarness(ctx, execCtx.ActorID, execCtx.WorkspaceID, ideaID)
	if err != nil {
		return marshalToolResult(map[string]any{"error": "access_or_not_found", "message": "Idea is not accessible in this workspace."})
	}
	return marshalToolResult(map[string]any{
		"id":       snap.ID.String(),
		"title":    sanitizeTextForLLM(snap.Title),
		"summary":  sanitizeTextForLLM(snap.Summary),
		"category": sanitizeTextForLLM(snap.Category),
		"tags":     snap.Tags,
		"status":   snap.Status,
	})
}

func (s *Service) execReadProjectTool(ctx context.Context, execCtx toolExecContext, rawArgs json.RawMessage) string {
	if s.projects == nil {
		return marshalToolResult(map[string]any{"error": "unavailable", "message": "Project reader is not configured."})
	}
	var args struct {
		ProjectID string `json:"projectId"`
	}
	if !unmarshalToolArgs(rawArgs, &args) {
		return marshalToolResult(map[string]any{"error": "invalid_arguments", "message": "projectId is required"})
	}
	projectID, err := id.ParseProject(strings.TrimSpace(args.ProjectID))
	if err != nil {
		return marshalToolResult(map[string]any{"error": "invalid_project_id", "message": "Invalid projectId format."})
	}
	snap, err := s.projects.ReadProjectForHarness(ctx, execCtx.ActorID, execCtx.WorkspaceID, projectID)
	if err != nil {
		return marshalToolResult(map[string]any{"error": "access_or_not_found", "message": "Project is not accessible in this workspace."})
	}
	return marshalToolResult(map[string]any{
		"id":      snap.ID.String(),
		"name":    sanitizeTextForLLM(snap.Name),
		"slug":    snap.Slug,
		"summary": sanitizeTextForLLM(snap.Summary),
		"stage":   snap.Stage,
		"repoUrl": snap.RepoURL,
	})
}

func (s *Service) execSaveReportTool(
	ctx context.Context,
	execCtx toolExecContext,
	state *toolExecState,
	rawArgs json.RawMessage,
) (string, error) {
	var args struct {
		Summary       string           `json:"summary"`
		MarkdownBody  string           `json:"markdownBody"`
		OpenQuestions []string         `json:"openQuestions"`
		Sources       []ResearchSource `json:"sources"`
	}
	if !unmarshalToolArgs(rawArgs, &args) {
		return marshalToolResult(map[string]any{"error": "invalid_arguments", "message": "Invalid report arguments."}), nil
	}
	body := sanitizeTextForLLM(strings.TrimSpace(args.MarkdownBody))
	if body == "" {
		return marshalToolResult(map[string]any{"error": "invalid_arguments", "message": "markdownBody is required"}), nil
	}
	summary := sanitizeTextForLLM(strings.TrimSpace(args.Summary))
	if summary == "" {
		summary = truncateString(body, 240)
	}

	state.addSources(args.Sources)
	report, err := s.store.InsertIdeaResearchReport(ctx, ResearchReport{
		ID:            id.NewReport(),
		WorkspaceID:   execCtx.WorkspaceID,
		IdeaID:        execCtx.IdeaID,
		SessionID:     execCtx.SessionID,
		TaskID:        execCtx.TaskID,
		OperationID:   execCtx.OperationID,
		ActorID:       execCtx.ActorID,
		ModelID:       execCtx.ModelID,
		Mode:          execCtx.Mode,
		Topic:         execCtx.Topic,
		Question:      execCtx.Question,
		Summary:       summary,
		MarkdownBody:  body,
		Sources:       append([]ResearchSource(nil), state.gatheredSources...),
		OpenQuestions: args.OpenQuestions,
		StopReason:    StopReasonCompleted,
	})
	if err != nil {
		return "", fmt.Errorf("persist research report: %w", err)
	}
	state.savedReport = &report
	return marshalToolResult(map[string]any{
		"reportId": report.ID.String(),
		"saved":    true,
	}), nil
}

// sanitizeTextForLLM scrubs common secret/token patterns before sending context
// to external LLM providers or public search endpoints.
func sanitizeTextForLLM(raw string) string {
	if raw == "" {
		return ""
	}
	return secretPattern.ReplaceAllString(raw, "[REDACTED]")
}

func unmarshalToolArgs(raw json.RawMessage, dst any) bool {
	return json.Unmarshal(raw, dst) == nil
}

func marshalToolResult(payload map[string]any) string {
	raw, err := json.Marshal(payload)
	if err != nil {
		return `{"error":"encode_failed"}`
	}
	return string(raw)
}

func truncateString(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen]) + "..."
}

// PublicWebSearcher queries DuckDuckGo's public Instant Answer JSON endpoint using
// a bounded HTTP client with explicit timeout and response size limits.
type PublicWebSearcher struct {
	endpoint string
	client   *http.Client
}

// NewPublicWebSearcher constructs a bounded public web searcher.
func NewPublicWebSearcher(client *http.Client) *PublicWebSearcher {
	if client == nil {
		client = &http.Client{Timeout: publicSearchTimeout}
	}
	return &PublicWebSearcher{
		endpoint: "https://api.duckduckgo.com/",
		client:   client,
	}
}

// Search retrieves public summary snippets and source URLs for query.
func (w *PublicWebSearcher) Search(ctx context.Context, query string, maxResults int) ([]ResearchSource, error) {
	endpoint := fmt.Sprintf("%s?q=%s&format=json&no_html=1&skip_disambig=1", w.endpoint, url.QueryEscape(query))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("build web search request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "SoloMast-Research/1.0")

	resp, err := w.client.Do(req) //nolint:gosec // G704: endpoint is fixed to public DuckDuckGo JSON API
	if err != nil {
		return nil, fmt.Errorf("execute web search: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("web search returned HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxSearchBodyBytes))
	if err != nil {
		return nil, fmt.Errorf("read web search body: %w", err)
	}

	var ddg struct {
		Heading        string `json:"Heading"`
		AbstractText   string `json:"AbstractText"`
		AbstractURL    string `json:"AbstractURL"`
		RelatedTopics  []struct {
			Text     string `json:"Text"`
			FirstURL string `json:"FirstURL"`
		} `json:"RelatedTopics"`
	}
	if err := json.Unmarshal(raw, &ddg); err != nil {
		return nil, fmt.Errorf("decode web search response: %w", err)
	}

	var results []ResearchSource
	if ddg.AbstractURL != "" && ddg.AbstractText != "" {
		results = append(results, ResearchSource{
			Title:   ddg.Heading,
			URL:     ddg.AbstractURL,
			Snippet: ddg.AbstractText,
		})
	}
	for _, topic := range ddg.RelatedTopics {
		if len(results) >= maxResults {
			break
		}
		if topic.FirstURL == "" || topic.Text == "" {
			continue
		}
		results = append(results, ResearchSource{
			Title:   truncateString(topic.Text, 80),
			URL:     topic.FirstURL,
			Snippet: topic.Text,
		})
	}
	return results, nil
}
