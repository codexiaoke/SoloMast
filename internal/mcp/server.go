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
	"slices"
	"strings"

	"solomast/internal/agents"
	"solomast/internal/configs"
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
	RecentProjectReports(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, projectID id.ProjectID) ([]agents.Report, error)
	RecordReport(ctx context.Context, in agents.CreateReportInput) (agents.Report, error)
}

// ProjectBackend defines the least-privilege project, memory, idea, and task operations exposed via MCP.
type ProjectBackend interface {
	ReadEnvironments(context.Context, projects.ProjectScope, string, int32) (projects.ProjectEnvironments, error)
	SaveEnvironment(context.Context, projects.ProjectScope, projects.EnvironmentChange) (projects.EnvironmentService, error)
	RecordDeployment(context.Context, projects.ProjectScope, projects.DeploymentReport) (projects.DeploymentRecord, error)
	ReadPlan(context.Context, projects.ProjectScope) (projects.ProjectPlan, error)
	SaveIteration(context.Context, projects.ProjectScope, projects.IterationChange) (projects.Iteration, error)
	SaveMilestone(context.Context, projects.ProjectScope, projects.MilestoneChange) (projects.Milestone, error)
	DocumentRepositories(context.Context, projects.ProjectScope) ([]string, error)
	ListDocuments(context.Context, projects.ProjectScope, string) ([]projects.DocumentHeader, error)
	GetDocument(context.Context, projects.ProjectScope, id.DocumentID, int32) (projects.DocumentDetail, error)
	SaveDocument(context.Context, projects.ProjectScope, projects.DocumentChange) (projects.DocumentHeader, error)
	ReviewDocument(context.Context, projects.ProjectScope, id.DocumentID, projects.DocumentReview) (projects.DocumentReview, error)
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
	Configs             configs.Service
	OnAgentReport       func(id.WorkspaceID)
	OnEnvironmentChange func(id.WorkspaceID)
	OnPlanChange        func(id.WorkspaceID)
	OnDocumentChange    func(id.WorkspaceID)
	OnWorkItemChange    func(id.WorkspaceID)
	Agents              AgentBackend
	Projects            ProjectBackend
	Logger              *slog.Logger
	Version             string
}

// Gateway serves explicitly registered remote MCP tools over Streamable HTTP (JSON-RPC 2.0).
type Gateway struct {
	configs             configs.Service
	onAgentReport       func(id.WorkspaceID)
	onEnvironmentChange func(id.WorkspaceID)
	onPlanChange        func(id.WorkspaceID)
	onDocumentChange    func(id.WorkspaceID)
	onWorkItemChange    func(id.WorkspaceID)
	agents              AgentBackend
	projects            ProjectBackend
	logger              *slog.Logger
	version             string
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
		configs:             cfg.Configs,
		onDocumentChange:    cfg.OnDocumentChange,
		onAgentReport:       cfg.OnAgentReport,
		onEnvironmentChange: cfg.OnEnvironmentChange,
		onPlanChange:        cfg.OnPlanChange,
		onWorkItemChange:    cfg.OnWorkItemChange,
		agents:              cfg.Agents,
		projects:            cfg.Projects,
		logger:              logger,
		version:             version,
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
			"tools": g.authorizedTools(authAgent),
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

	instructions := fmt.Sprintf("Connected to SoloMast workspace as %q (%s mode). Only authorized projects and non-personal tasks are accessible.",
		auth.Agent.Name, auth.Agent.PermissionMode)
	if auth.CanWrite() {
		instructions += " For an authorized project, read context before resuming. Read project documents with solomast_read_documents. Maintain hosted specifications via solomast_save_document and record reviews with solomast_review_document. For Git-backed files edit the repository first and sync committed documentation from the checkout using solomast docs sync --project <projectId>. Read solomast_read_iterations before maintaining iterations and milestones via solomast_save_iteration and solomast_save_milestone. Link existing tasks and only report real acceptance and releases. Use solomast_read_configs before solomast_change_config. Preview changes first and distinguish pending approval from publication. Read solomast_read_environments before updating service inventory via solomast_save_environment. Use solomast_record_deployment only for actual external outcomes. These tools do not execute or authorize deployments. Maintain project work items during the conversation with solomast_create_task and solomast_update_task. Reuse existing tasks, split work with parentId and keep progress current. Use solomast_record_memory for decisions and reusable notes from the conversation. Check recentReports before taking work. Report progress, blockers and completion with solomast_report_progress using the actual projectId, workItemId, repository-relative files, dependsOn task IDs and artifacts. At handoff use solomast_report_progress with projectId and status handoff. Do not ask the user to fill in a separate form. Never record secrets."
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
		"instructions": instructions,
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
	case readConfigs, changeConfig:
		payload, err = g.configCall(ctx, auth, params.Name, params.Arguments)
	case readEnvironments, saveEnvironment, recordDeployment:
		payload, err = g.environmentToolCall(ctx, auth, params.Name, params.Arguments)
	case readIterations, saveIteration, saveMilestone:
		payload, err = g.planToolCall(ctx, auth, params.Name, params.Arguments)
	case readDocs, saveDoc, reviewDoc:
		payload, err = g.documentToolCall(ctx, auth, params.Name, params.Arguments)
	case "solomast_record_memory":
		payload, err = g.toolRecordMemory(ctx, auth, params.Arguments)
	case "solomast_create_task":
		payload, err = g.toolCreateTask(ctx, auth, params.Arguments)
	case "solomast_update_task", "solomast_update_task_status":
		payload, err = g.toolUpdateTask(ctx, auth, params.Arguments, params.Name == "solomast_update_task_status")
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
		ProjectID  string `json:"projectId"`
		TaskOffset int    `json:"taskOffset"`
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
	const memoryLimit = 15
	if len(memories) > memoryLimit {
		// Keep the current handoff reachable even after a long run of unrelated notes.
		handoff := slices.IndexFunc(memories, func(m projects.ProjectMemory) bool {
			return m.Kind == projects.MemoryKindHandoff
		})
		if handoff >= memoryLimit {
			memories[memoryLimit-1] = memories[handoff]
		}
		memories = memories[:memoryLimit]
	}

	scopeAll := projects.WorkItemScopeAll
	tasksPage, err := g.projects.ListWorkItems(ctx, auth.Agent.CreatedBy, projects.ListWorkItemsFilter{
		WorkspaceID: auth.Agent.WorkspaceID,
		ProjectID:   &prjID,
		Scope:       &scopeAll,
		Limit:       30, Offset: max(0, args.TaskOffset),
	})
	if err != nil {
		return nil, err
	}

	tasks := make([]map[string]any, 0, len(tasksPage.Items))
	for _, t := range tasksPage.Items {
		if !t.PersonalOnly && t.ProjectID == prjID {
			tasks = append(tasks, taskResult(t))
		}
	}

	type memEntry struct {
		ID        string `json:"id"`
		Kind      string `json:"kind"`
		Title     string `json:"title"`
		Content   string `json:"content"`
		Confirmed bool   `json:"confirmed"`
		Outcome   string `json:"outcome,omitempty"`
	}
	memEntries := make([]memEntry, 0, len(memories))
	for _, m := range memories {
		outcome, _ := m.Metadata["outcome"].(string)
		memEntries = append(memEntries, memEntry{
			ID:        m.ID.String(),
			Kind:      string(m.Kind),
			Title:     m.Title,
			Content:   m.Content,
			Confirmed: m.Confirmed,
			Outcome:   outcome,
		})
	}

	reports, err := g.agents.RecentProjectReports(ctx, auth.Agent.CreatedBy, auth.Agent.WorkspaceID, prjID)
	if err != nil {
		return nil, err
	}
	recent := make([]map[string]any, 0, len(reports))
	for _, r := range reports {
		recent = append(recent, map[string]any{
			"agentId": r.AgentID, "agentName": r.AgentName, "deviceLabel": r.DeviceLabel,
			"status": r.Status, "summary": r.Summary, "createdAt": r.CreatedAt,
			"workItemId": r.WorkItemID, "files": r.Files, "dependsOn": r.DependsOn, "artifacts": r.Artifacts,
			"branch": r.Branch, "syncState": r.SyncState, "handoverNote": r.HandoverNote,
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
		"memories":      memEntries,
		"recentReports": recent,
		"tasks":         tasks, "taskTotal": tasksPage.Total,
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
		ProjectID    string   `json:"projectId"`
		Status       string   `json:"status"`
		Summary      string   `json:"summary"`
		HandoverNote string   `json:"handoverNote"`
		Goal         string   `json:"goal"`
		Questions    string   `json:"questions"`
		Acceptance   string   `json:"acceptance"`
		Artifacts    string   `json:"artifacts"`
		WorkItemID   string   `json:"workItemId"`
		Files        []string `json:"files"`
		DependsOn    []string `json:"dependsOn"`
		Branch       string   `json:"branch"`
		SyncState    string   `json:"syncState"`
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

	if len(args.DependsOn) > 20 {
		return nil, apperr.InvalidArgument("INVALID_DEPENDENCIES", "Report at most 20 dependencies.")
	}
	taskIDs := args.DependsOn
	if args.WorkItemID != "" {
		taskIDs = append([]string{args.WorkItemID}, taskIDs...)
	}
	seen := make(map[string]bool)
	for _, raw := range taskIDs {
		taskID, err := id.ParseWorkItem(raw)
		if err != nil || prjID.IsZero() || seen[raw] {
			return nil, apperr.InvalidArgument("INVALID_REPORT_TASK", "Use distinct project task IDs.")
		}
		seen[raw] = true
		task, err := g.projects.GetWorkItem(ctx, auth.Agent.CreatedBy, auth.Agent.WorkspaceID, taskID)
		if err != nil || task.PersonalOnly || task.Status == projects.WorkItemStatusInbox || task.ProjectID != prjID {
			return nil, apperr.InvalidArgument("INVALID_REPORT_TASK", "Use shared tasks in the reported project.")
		}
	}

	status := agents.ReportStatus(strings.TrimSpace(args.Status))
	if status == "" {
		status = agents.ReportStatusWorking
	}
	args.Goal = strings.TrimSpace(args.Goal)
	args.Questions = strings.TrimSpace(args.Questions)
	args.Acceptance = strings.TrimSpace(args.Acceptance)
	args.Artifacts = strings.TrimSpace(args.Artifacts)
	// Validate before recording progress so a too-large brief cannot silently lose its mirror.
	if status == agents.ReportStatusHandoff && !prjID.IsZero() &&
		(len(args.Goal) > 200 || len(args.Questions) > 2000 || len(args.Acceptance) > 2000 || len(args.Artifacts) > 2000) {
		return nil, apperr.InvalidArgument("INVALID_HANDOFF", "Use at most 200 bytes for the goal and 2000 bytes per handoff field.")
	}

	rep, err := g.agents.RecordReport(ctx, agents.CreateReportInput{
		ActorID:      auth.Agent.CreatedBy,
		WorkspaceID:  auth.Agent.WorkspaceID,
		AgentID:      auth.Agent.ID,
		ProjectID:    prjID,
		Status:       status,
		Summary:      args.Summary,
		HandoverNote: args.HandoverNote,
		Branch:       args.Branch,
		SyncState:    args.SyncState,
		WorkItemID:   args.WorkItemID, Files: args.Files, DependsOn: args.DependsOn, Artifacts: args.Artifacts,
	})
	if err != nil {
		return nil, err
	}

	// Automatically mirror handover reports into project memory so cross-device continuation sees them.
	memoryRecorded := false
	if status == agents.ReportStatusHandoff && !prjID.IsZero() {
		title := args.Goal
		if title == "" {
			title = fmt.Sprintf("[%s] Handover", auth.Agent.Name)
		}
		var content strings.Builder
		content.WriteString(rep.Summary)
		if auth.Agent.DeviceLabel != "" {
			fmt.Fprintf(&content, "\n\nDevice: %s", auth.Agent.DeviceLabel)
		}
		if rep.Branch != "" {
			fmt.Fprintf(&content, "\n\nBranch: %s (sync: %s)", rep.Branch, rep.SyncState)
		} else {
			fmt.Fprintf(&content, "\n\nSync: %s", rep.SyncState)
		}
		if rep.HandoverNote != "" {
			fmt.Fprintf(&content, "\n\nNext steps:\n%s", rep.HandoverNote)
		}
		if args.Questions != "" {
			fmt.Fprintf(&content, "\n\nOpen questions:\n%s", args.Questions)
		}
		if args.Acceptance != "" {
			fmt.Fprintf(&content, "\n\nAcceptance criteria:\n%s", args.Acceptance)
		}
		if args.Artifacts != "" {
			fmt.Fprintf(&content, "\n\nArtifacts:\n%s", args.Artifacts)
		}
		if _, memErr := g.projects.CreateProjectMemory(ctx, projects.CreateProjectMemoryInput{
			ActorID:       auth.Agent.CreatedBy,
			WorkspaceID:   auth.Agent.WorkspaceID,
			ProjectID:     prjID,
			AgentID:       auth.Agent.ID,
			AgentReportID: rep.ID,
			Kind:          projects.MemoryKindHandoff,
			Title:         title,
			Content:       content.String(),
			Metadata: map[string]any{
				"agentName":   auth.Agent.Name,
				"deviceLabel": auth.Agent.DeviceLabel, "branch": rep.Branch, "syncState": rep.SyncState,
				"summary": rep.Summary, "next": rep.HandoverNote,
				"workItemId": rep.WorkItemID, "dependsOn": rep.DependsOn, "files": rep.Files,
				"questions": args.Questions, "acceptance": args.Acceptance, "artifacts": args.Artifacts,
			},
		}); memErr != nil {
			g.logger.Warn("failed to mirror agent handover into project memory", "agentId", auth.Agent.ID.String(), "err", memErr)
		} else {
			memoryRecorded = true
		}
	}

	if g.onAgentReport != nil {
		g.onAgentReport(auth.Agent.WorkspaceID)
	}
	return map[string]any{
		"reportId":       rep.ID.String(),
		"status":         string(rep.Status),
		"memoryRecorded": memoryRecorded,
	}, nil
}

func (g *Gateway) authorizedTools(auth agents.AuthenticatedAgent) []toolDefinition {
	tools := []toolDefinition{
		documentTool(readDocs), planTool(readIterations), environmentTool(readEnvironments),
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
			Description: "Read an authorized project's details, recent memories and handoffs, the latest reports from up to 20 agents, and project tasks.",
			InputSchema: map[string]any{
				"type":     "object",
				"required": []string{"projectId"},
				"properties": map[string]any{
					"projectId":  map[string]any{"type": "string", "description": "Target project ID (prj_...)."},
					"taskOffset": map[string]any{"type": "integer", "minimum": 0, "description": "Offset for the next page of 30 project tasks."},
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
			environmentTool(saveEnvironment), environmentTool(recordDeployment),
			recordMemoryTool(), planTool(saveIteration), planTool(saveMilestone), documentTool(saveDoc), documentTool(reviewDoc),
			toolDefinition{
				Name:        "solomast_report_progress",
				Description: "Report current progress, blocker, or cross-device handover note back to SoloMast (handover reports also append to project memory).",
				InputSchema: map[string]any{
					"type":     "object",
					"required": []string{"summary"},
					"properties": map[string]any{
						"projectId":    map[string]any{"type": "string", "description": "Optional authorized project ID (prj_...)."},
						"status":       map[string]any{"type": "string", "enum": []string{"working", "blocked", "handoff", "completed"}},
						"workItemId":   map[string]any{"type": "string", "description": "Current shared task in this project."},
						"files":        map[string]any{"type": "array", "maxItems": 64, "items": map[string]any{"type": "string"}, "description": "Repository-relative paths currently being changed. Never send absolute paths or secrets."},
						"dependsOn":    map[string]any{"type": "array", "maxItems": 20, "uniqueItems": true, "items": map[string]any{"type": "string"}, "description": "Other shared task IDs in this project that this work depends on."},
						"summary":      map[string]any{"type": "string", "description": "Concise summary of progress or current state."},
						"handoverNote": map[string]any{"type": "string", "description": "Next steps or context for another device/agent to resume."},
						"goal":         map[string]any{"type": "string", "description": "Current goal for a project handoff, up to 200 UTF-8 bytes."},
						"questions":    map[string]any{"type": "string", "description": "Open questions, blockers and who needs to respond."},
						"acceptance":   map[string]any{"type": "string", "description": "What would demonstrate completion."},
						"artifacts":    map[string]any{"type": "string", "description": "Relevant commits, files or links. Omit secrets."},
						"branch":       map[string]any{"type": "string", "description": "Active Git branch name."},
						"syncState":    map[string]any{"type": "string", "enum": []string{"clean", "dirty", "ahead", "behind", "unknown"}},
					},
				},
			},
			taskTool(true), taskTool(false),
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
	if g.configs != nil {
		tools = append(tools, configTool(readConfigs))
		if auth.CanWrite() {
			tools = append(tools, configTool(changeConfig))
		}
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

func agentProjectScope(auth agents.AuthenticatedAgent, raw json.RawMessage, write bool) (projects.ProjectScope, error) {
	var target struct {
		ProjectID string `json:"projectId"`
	}
	if err := json.Unmarshal(raw, &target); err != nil {
		return projects.ProjectScope{}, apperr.InvalidArgument("INVALID_ARGUMENTS", "Project ID required.")
	}
	project, err := id.ParseProject(target.ProjectID)
	if err != nil {
		return projects.ProjectScope{}, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project.")
	}
	if (write && !auth.CanWrite()) || !auth.CanAccessProject(project, write) {
		return projects.ProjectScope{}, apperr.Forbidden("PROJECT_ACCESS_DENIED", "Not authorized for this project operation.")
	}
	return projects.ProjectScope{WorkspaceID: auth.Agent.WorkspaceID, ProjectID: project, ActorID: auth.Agent.CreatedBy, AgentID: auth.Agent.ID, AgentName: auth.Agent.Name}, nil
}
