// Package mcp hosts the panel remote Streamable HTTP MCP gateway.
// Only explicitly authorized tools are registered; management endpoints and
// private personal records are never auto-exposed as MCP tools.
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"solomast/internal/agents"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/projects"
)

const (
	maxMCPRequestBytes = 1 << 20 // 1 MiB cap per JSON-RPC request
	defaultProtocolVer = "2025-03-26"
	serverName         = "solomast-mcp"
)

// AgentBackend defines the external agent authentication and report capabilities required by MCP.
type AgentBackend interface {
	AuthenticateToken(ctx context.Context, rawToken string) (agents.AuthenticatedAgent, error)
	RecordReport(ctx context.Context, in agents.CreateReportInput) (agents.Report, error)
}

// ProjectBackend defines the least-privilege project, memory, idea, and task operations exposed via MCP.
type ProjectBackend interface {
	ListProjects(ctx context.Context, actorID id.UserID, filter projects.ListProjectsFilter) (projects.ProjectPage, error)
	GetProject(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID) (projects.Project, error)
	ListProjectMemories(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID) ([]projects.ProjectMemory, error)
	CreateProjectMemory(ctx context.Context, in projects.CreateProjectMemoryInput) (projects.ProjectMemory, error)
	ListIdeas(ctx context.Context, actorID id.UserID, filter projects.ListIdeasFilter) (projects.IdeasPage, error)
	ListWorkItems(ctx context.Context, actorID id.UserID, filter projects.ListWorkItemsFilter) (projects.WorkItemPage, error)
	GetWorkItem(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, workItemID id.WorkItemID) (projects.WorkItem, error)
	CreateWorkItem(ctx context.Context, in projects.CreateWorkItemInput) (projects.WorkItem, error)
	UpdateWorkItem(ctx context.Context, in projects.UpdateWorkItemInput) (projects.WorkItem, error)
}

// Config configures the Streamable HTTP MCP gateway dependencies.
type Config struct {
	Agents   AgentBackend
	Projects ProjectBackend
	Logger   *slog.Logger
	Version  string
}

// Gateway serves explicitly registered remote MCP tools over Streamable HTTP (JSON-RPC 2.0).
type Gateway struct {
	agents   AgentBackend
	projects ProjectBackend
	logger   *slog.Logger
	version  string
}

// NewGateway constructs a remote MCP gateway with explicit domain backends.
// When called without arguments, it returns an unconfigured gateway that rejects calls with 503.
func NewGateway(cfgs ...Config) *Gateway {
	var cfg Config
	if len(cfgs) > 0 {
		cfg = cfgs[0]
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	version := cfg.Version
	if version == "" {
		version = "0.1.0-dev"
	}
	return &Gateway{
		agents:   cfg.Agents,
		projects: cfg.Projects,
		logger:   logger,
		version:  version,
	}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

type toolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
}

type toolCallResult struct {
	Content []toolTextContent `json:"content"`
	IsError bool              `json:"isError,omitempty"`
}

type toolTextContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// ServeHTTP handles Streamable HTTP MCP JSON-RPC 2.0 requests authenticated via Bearer agent tokens.
func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if g.agents == nil || g.projects == nil {
		writeHTTPJSON(w, http.StatusServiceUnavailable, map[string]any{
			"code":    "MCP_NOT_CONFIGURED",
			"message": "Remote MCP gateway is not configured on this panel.",
		})
		return
	}

	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeHTTPJSON(w, http.StatusMethodNotAllowed, map[string]any{
			"code":    "METHOD_NOT_ALLOWED",
			"message": "Send JSON-RPC 2.0 MCP requests via POST /mcp with Authorization: Bearer <token>.",
		})
		return
	}

	rawToken, ok := extractBearerToken(r.Header.Get("Authorization"))
	if !ok {
		writeHTTPJSON(w, http.StatusUnauthorized, map[string]any{
			"code":    "UNAUTHENTICATED",
			"message": "Missing Authorization: Bearer <agent_token> header.",
		})
		return
	}

	authAgent, err := g.agents.AuthenticateToken(r.Context(), rawToken)
	if err != nil {
		var (
			status int
			code   string
			msg    string
		)
		if appErr, ok := errors.AsType[*apperr.Error](err); ok {
			status = appErr.HTTPStatus()
			code = appErr.Code
			msg = appErr.Message
		} else {
			g.logger.Error("mcp authenticate agent failed", "err", err)
			status = http.StatusInternalServerError
			code = "INTERNAL_ERROR"
			msg = "Failed to verify external agent token."
		}
		writeHTTPJSON(w, status, map[string]any{"code": code, "message": msg})
		return
	}

	limited := io.LimitReader(r.Body, maxMCPRequestBytes+1)
	body, err := io.ReadAll(limited)
	if err != nil {
		writeRPCError(w, nil, -32700, "Failed to read request body.")
		return
	}
	if len(body) > maxMCPRequestBytes {
		writeHTTPJSON(w, http.StatusRequestEntityTooLarge, map[string]any{
			"code":    "PAYLOAD_TOO_LARGE",
			"message": "MCP request payload exceeds 1 MiB limit.",
		})
		return
	}

	var req rpcRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeRPCError(w, nil, -32700, "Invalid JSON-RPC payload.")
		return
	}
	if req.JSONRPC != "" && req.JSONRPC != "2.0" {
		writeRPCError(w, req.ID, -32600, "Only JSON-RPC 2.0 is supported.")
		return
	}

	// JSON-RPC notifications (such as notifications/initialized) carry no id and expect 202 Accepted.
	if len(req.ID) == 0 || string(req.ID) == "null" {
		if strings.HasPrefix(req.Method, "notifications/") {
			w.WriteHeader(http.StatusAccepted)
			return
		}
	}

	switch req.Method {
	case "initialize":
		g.handleInitialize(w, req, authAgent)
	case "ping":
		writeRPCResult(w, req.ID, map[string]any{})
	case "tools/list":
		writeRPCResult(w, req.ID, map[string]any{
			"tools": authorizedTools(authAgent),
		})
	case "tools/call":
		g.handleToolCall(r.Context(), w, req, authAgent)
	default:
		writeRPCError(w, req.ID, -32601, fmt.Sprintf("Unsupported MCP method %q.", req.Method))
	}
}

func (g *Gateway) handleInitialize(w http.ResponseWriter, req rpcRequest, auth agents.AuthenticatedAgent) {
	var params struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(req.Params, &params)
	proto := defaultProtocolVer
	if params.ProtocolVersion == "2024-11-05" || params.ProtocolVersion == "2025-03-26" {
		proto = params.ProtocolVersion
	}

	w.Header().Set("Mcp-Session-Id", auth.Agent.ID.String())
	writeRPCResult(w, req.ID, map[string]any{
		"protocolVersion": proto,
		"capabilities": map[string]any{
			"tools": map[string]any{
				"listChanged": false,
			},
		},
		"serverInfo": map[string]any{
			"name":    serverName,
			"version": g.version,
		},
		"instructions": fmt.Sprintf(
			"Connected to SoloMast workspace as %q (%s mode). Only authorized projects and non-personal tasks are accessible.",
			auth.Agent.Name,
			auth.Agent.PermissionMode,
		),
	})
}

func (g *Gateway) handleToolCall(ctx context.Context, w http.ResponseWriter, req rpcRequest, auth agents.AuthenticatedAgent) {
	var params toolCallParams
	if err := json.Unmarshal(req.Params, &params); err != nil || strings.TrimSpace(params.Name) == "" {
		writeRPCError(w, req.ID, -32602, "Invalid tools/call parameters.")
		return
	}

	var (
		payload any
		err     error
	)
	switch params.Name {
	case "solomast_list_projects":
		payload, err = g.toolListProjects(ctx, auth, params.Arguments)
	case "solomast_get_project_context":
		payload, err = g.toolGetProjectContext(ctx, auth, params.Arguments)
	case "solomast_list_ideas":
		payload, err = g.toolListIdeas(ctx, auth, params.Arguments)
	case "solomast_report_progress":
		payload, err = g.toolReportProgress(ctx, auth, params.Arguments)
	case "solomast_create_task":
		payload, err = g.toolCreateTask(ctx, auth, params.Arguments)
	case "solomast_update_task_status":
		payload, err = g.toolUpdateTaskStatus(ctx, auth, params.Arguments)
	default:
		writeRPCError(w, req.ID, -32602, fmt.Sprintf("Unknown or unauthorized MCP tool %q.", params.Name))
		return
	}

	if err != nil {
		msg := "Tool execution failed."
		if appErr, ok := errors.AsType[*apperr.Error](err); ok {
			msg = appErr.Message
		} else {
			g.logger.Error("mcp tool execution failed", "tool", params.Name, "agentId", auth.Agent.ID.String(), "err", err)
		}
		writeRPCResult(w, req.ID, toolCallResult{
			IsError: true,
			Content: []toolTextContent{{Type: "text", Text: msg}},
		})
		return
	}

	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		g.logger.Error("mcp marshal tool result failed", "tool", params.Name, "err", err)
		writeRPCError(w, req.ID, -32603, "Failed to encode tool result.")
		return
	}
	writeRPCResult(w, req.ID, toolCallResult{
		Content: []toolTextContent{{Type: "text", Text: string(encoded)}},
	})
}

func (g *Gateway) toolListProjects(ctx context.Context, auth agents.AuthenticatedAgent, rawArgs json.RawMessage) (any, error) {
	var args struct {
		Query string `json:"query"`
	}
	if len(rawArgs) > 0 {
		_ = json.Unmarshal(rawArgs, &args)
	}
	var qPtr *string
	if trimmed := strings.TrimSpace(args.Query); trimmed != "" {
		qPtr = &trimmed
	}

	page, err := g.projects.ListProjects(ctx, auth.Agent.CreatedBy, projects.ListProjectsFilter{
		WorkspaceID: auth.Agent.WorkspaceID,
		Query:       qPtr,
		Limit:       100,
	})
	if err != nil {
		return nil, err
	}

	type projectSummary struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Slug    string `json:"slug"`
		Stage   string `json:"stage"`
		Summary string `json:"summary"`
		RepoURL string `json:"repoUrl,omitempty"`
	}
	items := make([]projectSummary, 0, len(page.Items))
	for _, p := range page.Items {
		if !auth.CanAccessProject(p.ID, false) {
			continue
		}
		items = append(items, projectSummary{
			ID:      p.ID.String(),
			Name:    p.Name,
			Slug:    p.Slug,
			Stage:   string(p.Stage),
			Summary: p.Summary,
			RepoURL: p.RepoURL,
		})
	}
	return map[string]any{"items": items, "total": len(items)}, nil
}

func (g *Gateway) toolGetProjectContext(ctx context.Context, auth agents.AuthenticatedAgent, rawArgs json.RawMessage) (any, error) {
	var args struct {
		ProjectID string `json:"projectId"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return nil, apperr.InvalidArgument("INVALID_ARGUMENTS", "projectId is required.")
	}
	prjID, err := id.ParseProject(args.ProjectID)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid projectId format.")
	}
	if !auth.CanAccessProject(prjID, false) {
		return nil, apperr.Forbidden("PROJECT_ACCESS_DENIED", "This agent is not authorized to read the requested project.")
	}

	prj, err := g.projects.GetProject(ctx, auth.Agent.CreatedBy, auth.Agent.WorkspaceID, prjID)
	if err != nil {
		return nil, err
	}
	memories, err := g.projects.ListProjectMemories(ctx, auth.Agent.CreatedBy, auth.Agent.WorkspaceID, prjID)
	if err != nil {
		return nil, err
	}
	if len(memories) > 15 {
		memories = memories[:15]
	}

	scopeAll := projects.WorkItemScopeAll
	tasksPage, err := g.projects.ListWorkItems(ctx, auth.Agent.CreatedBy, projects.ListWorkItemsFilter{
		WorkspaceID: auth.Agent.WorkspaceID,
		ProjectID:   &prjID,
		Scope:       &scopeAll,
		Limit:       30,
	})
	if err != nil {
		return nil, err
	}

	type taskEntry struct {
		ID       string   `json:"id"`
		Title    string   `json:"title"`
		Status   string   `json:"status"`
		Priority string   `json:"priority"`
		DueDate  string   `json:"dueDate,omitempty"`
		Tags     []string `json:"tags,omitempty"`
	}
	tasks := make([]taskEntry, 0, len(tasksPage.Items))
	for _, t := range tasksPage.Items {
		// Never leak personal-only tasks to external coding agents.
		if t.PersonalOnly {
			continue
		}
		tasks = append(tasks, taskEntry{
			ID:       t.ID.String(),
			Title:    t.Title,
			Status:   string(t.Status),
			Priority: string(t.Priority),
			DueDate:  t.DueDate,
			Tags:     t.Tags,
		})
	}

	type memEntry struct {
		ID      string `json:"id"`
		Kind    string `json:"kind"`
		Title   string `json:"title"`
		Content string `json:"content"`
	}
	memEntries := make([]memEntry, 0, len(memories))
	for _, m := range memories {
		memEntries = append(memEntries, memEntry{
			ID:      m.ID.String(),
			Kind:    string(m.Kind),
			Title:   m.Title,
			Content: m.Content,
		})
	}

	return map[string]any{
		"project": map[string]any{
			"id":      prj.ID.String(),
			"name":    prj.Name,
			"slug":    prj.Slug,
			"stage":   string(prj.Stage),
			"summary": prj.Summary,
			"repoUrl": prj.RepoURL,
		},
		"memories": memEntries,
		"tasks":    tasks,
	}, nil
}

func (g *Gateway) toolListIdeas(ctx context.Context, auth agents.AuthenticatedAgent, rawArgs json.RawMessage) (any, error) {
	var args struct {
		Query  string `json:"query"`
		Status string `json:"status"`
		Limit  int    `json:"limit"`
	}
	if len(rawArgs) > 0 {
		_ = json.Unmarshal(rawArgs, &args)
	}
	limit := args.Limit
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	var qPtr *string
	if trimmed := strings.TrimSpace(args.Query); trimmed != "" {
		qPtr = &trimmed
	}
	var statusPtr *projects.IdeaStatus
	if trimmed := strings.TrimSpace(args.Status); trimmed != "" {
		s := projects.IdeaStatus(trimmed)
		statusPtr = &s
	}

	page, err := g.projects.ListIdeas(ctx, auth.Agent.CreatedBy, projects.ListIdeasFilter{
		WorkspaceID: auth.Agent.WorkspaceID,
		Status:      statusPtr,
		Query:       qPtr,
		Limit:       limit,
	})
	if err != nil {
		return nil, err
	}

	type ideaEntry struct {
		ID       string   `json:"id"`
		Title    string   `json:"title"`
		Summary  string   `json:"summary"`
		Category string   `json:"category,omitempty"`
		Status   string   `json:"status"`
		Tags     []string `json:"tags,omitempty"`
	}
	items := make([]ideaEntry, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, ideaEntry{
			ID:       item.ID.String(),
			Title:    item.Title,
			Summary:  item.Summary,
			Category: item.Category,
			Status:   string(item.Status),
			Tags:     item.Tags,
		})
	}
	return map[string]any{"items": items, "total": len(items)}, nil
}

func (g *Gateway) toolReportProgress(ctx context.Context, auth agents.AuthenticatedAgent, rawArgs json.RawMessage) (any, error) {
	if !auth.CanWrite() {
		return nil, apperr.Forbidden("WRITE_PERMISSION_REQUIRED", "Read-only external agents cannot push progress or handover reports.")
	}
	var args struct {
		ProjectID    string `json:"projectId"`
		Status       string `json:"status"`
		Summary      string `json:"summary"`
		HandoverNote string `json:"handoverNote"`
		Branch       string `json:"branch"`
		SyncState    string `json:"syncState"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return nil, apperr.InvalidArgument("INVALID_ARGUMENTS", "Invalid progress report arguments.")
	}

	var prjID id.ProjectID
	if strings.TrimSpace(args.ProjectID) != "" {
		parsed, err := id.ParseProject(args.ProjectID)
		if err != nil {
			return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid projectId format.")
		}
		if !auth.CanAccessProject(parsed, true) {
			return nil, apperr.Forbidden("PROJECT_WRITE_DENIED", "This agent lacks write permission on the specified project.")
		}
		prjID = parsed
	}

	status := agents.ReportStatus(strings.TrimSpace(args.Status))
	if status == "" {
		status = agents.ReportStatusWorking
	}

	rep, err := g.agents.RecordReport(ctx, agents.CreateReportInput{
		ActorID:         auth.Agent.CreatedBy,
		WorkspaceID:     auth.Agent.WorkspaceID,
		AgentID:         auth.Agent.ID,
		ProjectID:       prjID,
		Status:          status,
		Summary:         args.Summary,
		HandoverNote:    args.HandoverNote,
		Branch:          args.Branch,
		SyncState:       args.SyncState,
		SkipMemberCheck: true,
	})
	if err != nil {
		return nil, err
	}

	// Automatically mirror handover reports into project memory so cross-device continuation sees them.
	memoryRecorded := false
	if status == agents.ReportStatusHandoff && !prjID.IsZero() {
		var content strings.Builder
		content.WriteString(rep.Summary)
		if rep.Branch != "" {
			fmt.Fprintf(&content, "\n\nBranch: %s (sync: %s)", rep.Branch, rep.SyncState)
		}
		if rep.HandoverNote != "" {
			fmt.Fprintf(&content, "\n\nNext steps:\n%s", rep.HandoverNote)
		}
		if _, memErr := g.projects.CreateProjectMemory(ctx, projects.CreateProjectMemoryInput{
			ActorID:     auth.Agent.CreatedBy,
			WorkspaceID: auth.Agent.WorkspaceID,
			ProjectID:   prjID,
			Kind:        projects.MemoryKindHandoff,
			Title:       fmt.Sprintf("[%s] Handover", auth.Agent.Name),
			Content:     content.String(),
			Metadata:    map[string]any{"agentId": auth.Agent.ID.String(), "reportId": rep.ID.String()},
		}); memErr != nil {
			g.logger.Warn("failed to mirror agent handover into project memory", "agentId", auth.Agent.ID.String(), "err", memErr)
		} else {
			memoryRecorded = true
		}
	}

	return map[string]any{
		"reportId":       rep.ID.String(),
		"status":         string(rep.Status),
		"memoryRecorded": memoryRecorded,
	}, nil
}

func (g *Gateway) toolCreateTask(ctx context.Context, auth agents.AuthenticatedAgent, rawArgs json.RawMessage) (any, error) {
	if !auth.CanWrite() {
		return nil, apperr.Forbidden("WRITE_PERMISSION_REQUIRED", "Read-only external agents cannot create tasks.")
	}
	var args struct {
		ProjectID   string   `json:"projectId"`
		Title       string   `json:"title"`
		Description string   `json:"description"`
		Priority    string   `json:"priority"`
		DueDate     string   `json:"dueDate"`
		Tags        []string `json:"tags"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return nil, apperr.InvalidArgument("INVALID_ARGUMENTS", "Invalid task arguments.")
	}
	prjID, err := id.ParseProject(args.ProjectID)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Valid projectId is required to create a project task.")
	}
	if !auth.CanAccessProject(prjID, true) {
		return nil, apperr.Forbidden("PROJECT_WRITE_DENIED", "This agent lacks write permission on the specified project.")
	}

	created, err := g.projects.CreateWorkItem(ctx, projects.CreateWorkItemInput{
		ActorID:      auth.Agent.CreatedBy,
		WorkspaceID:  auth.Agent.WorkspaceID,
		ProjectID:    prjID,
		Title:        args.Title,
		Description:  args.Description,
		Status:       projects.WorkItemStatusTodo,
		Priority:     projects.WorkItemPriority(strings.TrimSpace(args.Priority)),
		DueDate:      args.DueDate,
		PersonalOnly: false,
		Tags:         args.Tags,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id":        created.ID.String(),
		"projectId": created.ProjectID.String(),
		"title":     created.Title,
		"status":    string(created.Status),
		"priority":  string(created.Priority),
	}, nil
}

func (g *Gateway) toolUpdateTaskStatus(ctx context.Context, auth agents.AuthenticatedAgent, rawArgs json.RawMessage) (any, error) {
	if !auth.CanWrite() {
		return nil, apperr.Forbidden("WRITE_PERMISSION_REQUIRED", "Read-only external agents cannot update task status.")
	}
	var args struct {
		WorkItemID string `json:"workItemId"`
		Status     string `json:"status"`
	}
	if err := json.Unmarshal(rawArgs, &args); err != nil {
		return nil, apperr.InvalidArgument("INVALID_ARGUMENTS", "workItemId and status are required.")
	}
	itemID, err := id.ParseWorkItem(args.WorkItemID)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORK_ITEM_ID", "Invalid workItemId format.")
	}
	targetStatus := projects.WorkItemStatus(strings.TrimSpace(args.Status))
	if targetStatus == "" || targetStatus == projects.WorkItemStatusInbox {
		return nil, apperr.InvalidArgument("INVALID_WORK_ITEM_STATUS", "Status must be todo, doing, review, done, or canceled.")
	}

	current, err := g.projects.GetWorkItem(ctx, auth.Agent.CreatedBy, auth.Agent.WorkspaceID, itemID)
	if err != nil {
		return nil, err
	}
	if current.PersonalOnly || current.ProjectID.IsZero() {
		return nil, apperr.Forbidden("PERSONAL_TASK_DENIED", "External agents can only update tasks bound to an authorized project.")
	}
	if !auth.CanAccessProject(current.ProjectID, true) {
		return nil, apperr.Forbidden("PROJECT_WRITE_DENIED", "This agent lacks write permission on this task's project.")
	}

	updated, err := g.projects.UpdateWorkItem(ctx, projects.UpdateWorkItemInput{
		ActorID:     auth.Agent.CreatedBy,
		WorkspaceID: auth.Agent.WorkspaceID,
		WorkItemID:  itemID,
		Status:      &targetStatus,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"id":        updated.ID.String(),
		"projectId": updated.ProjectID.String(),
		"title":     updated.Title,
		"status":    string(updated.Status),
	}, nil
}

func authorizedTools(auth agents.AuthenticatedAgent) []toolDefinition {
	tools := []toolDefinition{
		{
			Name:        "solomast_list_projects",
			Description: "List projects authorized for this external agent in the SoloMast workspace.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query": map[string]any{"type": "string", "description": "Optional search filter."},
				},
			},
		},
		{
			Name:        "solomast_get_project_context",
			Description: "Read an authorized project's details, recent architecture/handover memories, and active project tasks.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"projectId"},
				"properties": map[string]any{
					"projectId": map[string]any{"type": "string", "description": "Target project ID (prj_...)."},
				},
			},
		},
		{
			Name:        "solomast_list_ideas",
			Description: "List workspace ideas in the idea pool.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"query":  map[string]any{"type": "string"},
					"status": map[string]any{"type": "string", "enum": []string{"active", "shelved", "archived", "converted"}},
					"limit":  map[string]any{"type": "integer", "minimum": 1, "maximum": 50},
				},
			},
		},
	}

	if auth.CanWrite() {
		tools = append(tools,
			toolDefinition{
				Name:        "solomast_report_progress",
				Description: "Report current progress, blocker, or cross-device handover note back to SoloMast (handover reports also append to project memory).",
				InputSchema: map[string]any{
					"type":     "object",
					"required": []string{"summary"},
					"properties": map[string]any{
						"projectId":    map[string]any{"type": "string", "description": "Optional authorized project ID (prj_...)."},
						"status":       map[string]any{"type": "string", "enum": []string{"working", "blocked", "handoff", "completed"}},
						"summary":      map[string]any{"type": "string", "description": "Concise summary of progress or current state."},
						"handoverNote": map[string]any{"type": "string", "description": "Next steps or context for another device/agent to resume."},
						"branch":       map[string]any{"type": "string", "description": "Active Git branch name."},
						"syncState":    map[string]any{"type": "string", "enum": []string{"clean", "dirty", "ahead", "behind", "unknown"}},
					},
				},
			},
			toolDefinition{
				Name:        "solomast_create_task",
				Description: "Create a new task under an authorized project.",
				InputSchema: map[string]any{
					"type":     "object",
					"required": []string{"projectId", "title"},
					"properties": map[string]any{
						"projectId":   map[string]any{"type": "string"},
						"title":       map[string]any{"type": "string"},
						"description": map[string]any{"type": "string"},
						"priority":    map[string]any{"type": "string", "enum": []string{"low", "medium", "high", "urgent"}},
						"dueDate":     map[string]any{"type": "string", "description": "Optional YYYY-MM-DD deadline."},
						"tags":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					},
				},
			},
			toolDefinition{
				Name:        "solomast_update_task_status",
				Description: "Update the status of a project task in an authorized project.",
				InputSchema: map[string]any{
					"type":     "object",
					"required": []string{"workItemId", "status"},
					"properties": map[string]any{
						"workItemId": map[string]any{"type": "string"},
						"status":     map[string]any{"type": "string", "enum": []string{"todo", "doing", "review", "done", "canceled"}},
					},
				},
			},
		)
	}
	return tools
}

func extractBearerToken(header string) (string, bool) {
	trimmed := strings.TrimSpace(header)
	if len(trimmed) < len("Bearer ") {
		return "", false
	}
	if !strings.EqualFold(trimmed[:7], "Bearer ") {
		return "", false
	}
	token := strings.TrimSpace(trimmed[7:])
	if token == "" {
		return "", false
	}
	return token, true
}

func writeRPCResult(w http.ResponseWriter, id json.RawMessage, result any) {
	writeHTTPJSON(w, http.StatusOK, rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	})
}

func writeRPCError(w http.ResponseWriter, id json.RawMessage, code int, msg string) {
	writeHTTPJSON(w, http.StatusOK, rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &rpcError{Code: code, Message: msg},
	})
}

func writeHTTPJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
