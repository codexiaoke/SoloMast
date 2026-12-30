package harness

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// StartResearchInput holds parameters for launching a background idea research job.
type StartResearchInput struct {
	ActorID        id.UserID
	WorkspaceID    id.WorkspaceID
	IdeaID         id.IdeaID
	ModelID        id.ModelID
	SessionID      id.ConversationID
	Mode           ResearchMode
	Topic          string
	Question       string
	MaxSteps       int
	MaxTokens      int
	TimeoutSeconds int
}

// StartResearchResult returns identifiers returned with 202 Accepted to track progress.
type StartResearchResult struct {
	TaskID      id.TaskID
	OperationID id.OperationID
	SessionID   id.ConversationID
	StatusURL   string
}

// ResearchJobPayload carries sanitized background job inputs parsed from task.Payload.
type ResearchJobPayload struct {
	WorkspaceID    id.WorkspaceID
	ActorID        id.UserID
	TaskID         id.TaskID
	OperationID    id.OperationID
	IdeaID         id.IdeaID
	SessionID      id.ConversationID
	ModelID        id.ModelID
	Mode           ResearchMode
	Topic          string
	Question       string
	MaxSteps       int
	MaxTokens      int
	TimeoutSeconds int
}

// ParseResearchJobPayload decodes a persisted background_tasks payload map into
// a strongly typed ResearchJobPayload for the River research worker.
func ParseResearchJobPayload(
	workspaceID id.WorkspaceID,
	actorID id.UserID,
	taskID id.TaskID,
	operationID id.OperationID,
	payload map[string]any,
) (ResearchJobPayload, error) {
	sessionID, err := id.ParseConversation(stringField(payload, "sessionId"))
	if err != nil {
		return ResearchJobPayload{}, fmt.Errorf("parse sessionId: %w", err)
	}
	ideaID, err := id.ParseIdea(stringField(payload, "ideaId"))
	if err != nil {
		return ResearchJobPayload{}, fmt.Errorf("parse ideaId: %w", err)
	}
	modelID, err := id.ParseModel(stringField(payload, "modelId"))
	if err != nil {
		return ResearchJobPayload{}, fmt.Errorf("parse modelId: %w", err)
	}
	mode := ResearchMode(stringField(payload, "mode"))
	if mode == "" {
		mode = ResearchModeFocused
	}
	return ResearchJobPayload{
		WorkspaceID:    workspaceID,
		ActorID:        actorID,
		TaskID:         taskID,
		OperationID:    operationID,
		IdeaID:         ideaID,
		SessionID:      sessionID,
		ModelID:        modelID,
		Mode:           mode,
		Topic:          stringField(payload, "topic"),
		Question:       stringField(payload, "question"),
		MaxSteps:       intField(payload, "maxSteps"),
		MaxTokens:      intField(payload, "maxTokens"),
		TimeoutSeconds: intField(payload, "timeoutSeconds"),
	}, nil
}

func stringField(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	s, _ := v.(string)
	return s
}

func intField(m map[string]any, key string) int {
	v, ok := m[key]
	if !ok || v == nil {
		return 0
	}
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}

// StartIdeaResearch validates access, model availability, and budget upfront, creates
// or reuses a private harness session bound to the idea, and enqueues a durable River
// background job carrying zero plaintext credentials.
func (s *Service) StartIdeaResearch(ctx context.Context, in StartResearchInput) (StartResearchResult, error) {
	if in.WorkspaceID.IsZero() || in.IdeaID.IsZero() || in.ModelID.IsZero() {
		return StartResearchResult{}, apperr.InvalidArgument("INVALID_RESEARCH_REQUEST", "Workspace ID, idea ID, and model ID are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return StartResearchResult{}, err
	}
	if s.taskQueue == nil {
		return StartResearchResult{}, apperr.Unavailable("TASK_QUEUE_UNAVAILABLE", "Background task queue is not configured.", nil)
	}

	question := strings.TrimSpace(in.Question)
	if question == "" || len(question) > 4000 {
		return StartResearchResult{}, apperr.InvalidArgument("INVALID_RESEARCH_QUESTION", "Research question must be 1-4000 characters.")
	}
	mode := in.Mode
	if mode == "" {
		mode = ResearchModeFocused
	}
	if mode != ResearchModeFocused && mode != ResearchModeComprehensive {
		return StartResearchResult{}, apperr.InvalidArgument("INVALID_RESEARCH_MODE", "Mode must be focused or comprehensive.")
	}

	// Verify target idea exists and is readable in this workspace before queueing.
	var ideaTitle string
	if s.ideas != nil {
		snap, err := s.ideas.ReadIdeaForHarness(ctx, in.ActorID, in.WorkspaceID, in.IdeaID)
		if err != nil {
			return StartResearchResult{}, err
		}
		ideaTitle = snap.Title
	}

	// Validate the manually chosen model & budget before enqueuing; never auto-switch.
	if _, err := s.ResolveAuthorizedModel(ctx, in.ActorID, in.WorkspaceID, in.ModelID); err != nil {
		return StartResearchResult{}, err
	}

	topic := strings.TrimSpace(in.Topic)
	if topic == "" {
		if ideaTitle != "" {
			topic = ideaTitle
		} else {
			topic = truncateString(question, 80)
		}
	}

	var session Session
	var err error
	if !in.SessionID.IsZero() {
		session, err = s.loadOwnedSession(ctx, in.ActorID, in.WorkspaceID, in.SessionID)
		if err != nil {
			return StartResearchResult{}, err
		}
		if session.ModelID != in.ModelID {
			session, err = s.store.UpdateHarnessSessionModel(ctx, in.WorkspaceID, session.ID, in.ModelID)
			if err != nil {
				return StartResearchResult{}, fmt.Errorf("update research session model: %w", err)
			}
		}
	} else {
		session, err = s.CreateSession(ctx, CreateSessionInput{
			ActorID:     in.ActorID,
			WorkspaceID: in.WorkspaceID,
			Title:       "Research: " + topic,
			ModelID:     in.ModelID,
			IdeaID:      in.IdeaID,
		})
		if err != nil {
			return StartResearchResult{}, err
		}
	}

	maxSteps := clampInt(in.MaxSteps, defaultResearchMaxSteps, 1, hardResearchMaxSteps)
	maxTokens := clampInt(in.MaxTokens, defaultResearchMaxTokens, 500, hardResearchMaxTokens)
	timeoutSecs := clampInt(in.TimeoutSeconds, int(defaultResearchTimeout.Seconds()), 5, int(hardResearchTimeout.Seconds()))

	queued, err := s.taskQueue.EnqueueResearchTask(ctx, EnqueueResearchTaskRequest{
		ActorID:     in.ActorID,
		WorkspaceID: in.WorkspaceID,
		IdeaID:      in.IdeaID,
		Title:       "Research idea: " + topic,
		Payload: map[string]any{
			"sessionId":      session.ID.String(),
			"ideaId":         in.IdeaID.String(),
			"modelId":        in.ModelID.String(),
			"mode":           string(mode),
			"topic":          topic,
			"question":       sanitizeTextForLLM(question),
			"maxSteps":       maxSteps,
			"maxTokens":      maxTokens,
			"timeoutSeconds": timeoutSecs,
		},
	})
	if err != nil {
		return StartResearchResult{}, err
	}

	return StartResearchResult{
		TaskID:      queued.TaskID,
		OperationID: queued.OperationID,
		SessionID:   session.ID,
		StatusURL:   fmt.Sprintf("/api/v1/workspaces/%s/tasks/%s", in.WorkspaceID, queued.TaskID),
	}, nil
}

// ExecuteResearchJob runs inside the River research worker, executing the native Go
// read-only Harness loop with hard circuit breakers, SSE progress updates, and cited
// Markdown report persistence.
func (s *Service) ExecuteResearchJob(ctx context.Context, job ResearchJobPayload) (map[string]any, error) {
	session, err := s.loadOwnedSession(ctx, job.ActorID, job.WorkspaceID, job.SessionID)
	if err != nil {
		return nil, err
	}

	if _, err := s.store.AppendHarnessMessage(ctx, SessionMessage{
		ID:            id.NewMessage(),
		WorkspaceID:   job.WorkspaceID,
		SessionID:     session.ID,
		Role:          "user",
		Content:       sanitizeTextForLLM(job.Question),
		ModelID:       job.ModelID,
		TokenEstimate: int32(estimateTokens(job.Question)), //nolint:gosec // bounded question length
	}); err != nil {
		return nil, fmt.Errorf("append research prompt message: %w", err)
	}

	history, err := s.store.ListHarnessMessages(ctx, job.WorkspaceID, session.ID)
	if err != nil {
		return nil, fmt.Errorf("list research session messages: %w", err)
	}

	extraSystem := fmt.Sprintf(
		"You are conducting a %s background research task on idea %s (topic: %q). Use read_idea and web_search to verify facts, cite source URLs, list open questions, and call save_research_report to persist the final Markdown report.",
		job.Mode,
		job.IdeaID,
		job.Topic,
	)
	promptMsgs := buildPromptMessages(session, history, extraSystem)

	loopRes, err := s.runner.RunLoop(ctx, LoopRequest{
		ExecCtx: toolExecContext{
			WorkspaceID: job.WorkspaceID,
			ActorID:     job.ActorID,
			SessionID:   session.ID,
			ModelID:     job.ModelID,
			IdeaID:      job.IdeaID,
			TaskID:      job.TaskID,
			OperationID: job.OperationID,
			Mode:        job.Mode,
			Topic:       job.Topic,
			Question:    job.Question,
			AllowReport: true,
		},
		Messages:  promptMsgs,
		MaxSteps:  job.MaxSteps,
		MaxTokens: job.MaxTokens,
		Timeout:   time.Duration(job.TimeoutSeconds) * time.Second,
		ProgressFn: func(step string, progress *int16) {
			if s.taskQueue != nil && !job.TaskID.IsZero() {
				_ = s.taskQueue.UpdateResearchProgress(context.WithoutCancel(ctx), job.WorkspaceID, job.TaskID, step, progress)
			}
		},
	})
	if err != nil {
		return nil, err
	}

	if loopRes.StopReason == StopReasonCanceled {
		return nil, context.Canceled
	}

	for _, tm := range loopRes.ToolMessages {
		tm.ID = id.NewMessage()
		tm.WorkspaceID = job.WorkspaceID
		tm.SessionID = session.ID
		_, _ = s.store.AppendHarnessMessage(context.WithoutCancel(ctx), tm)
	}

	assistantBody := loopRes.Content
	if assistantBody == "" && loopRes.SavedReport != nil {
		assistantBody = loopRes.SavedReport.MarkdownBody
	}
	if assistantBody != "" {
		_, _ = s.store.AppendHarnessMessage(context.WithoutCancel(ctx), SessionMessage{
			ID:            id.NewMessage(),
			WorkspaceID:   job.WorkspaceID,
			SessionID:     session.ID,
			Role:          "assistant",
			Content:       assistantBody,
			ModelID:       job.ModelID,
			TokenEstimate: int32(estimateTokens(assistantBody)), //nolint:gosec // bounded by max response bytes
			Metadata: map[string]any{
				"stopReason": string(loopRes.StopReason),
			},
		})
	}
	_, _ = s.store.AddHarnessSessionTokens(context.WithoutCancel(ctx), job.WorkspaceID, session.ID, int64(loopRes.TotalTokens))

	out := map[string]any{
		"sessionId":     session.ID.String(),
		"stopReason":    string(loopRes.StopReason),
		"stepsExecuted": loopRes.StepsExecuted,
		"totalTokens":   loopRes.TotalTokens,
		"sourceCount":   len(loopRes.Sources),
	}
	if loopRes.SavedReport != nil {
		out["reportId"] = loopRes.SavedReport.ID.String()
		out["summary"] = loopRes.SavedReport.Summary
	}
	return out, nil
}

// ListIdeaResearchReports returns saved cited research reports attached to an idea.
func (s *Service) ListIdeaResearchReports(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, ideaID id.IdeaID) ([]ResearchReport, error) {
	if workspaceID.IsZero() || ideaID.IsZero() {
		return nil, apperr.InvalidArgument("INVALID_ID", "Workspace ID and idea ID are required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return nil, err
	}
	items, err := s.store.ListIdeaResearchReports(ctx, workspaceID, ideaID)
	if err != nil {
		return nil, fmt.Errorf("list idea research reports: %w", err)
	}
	return items, nil
}

// GetIdeaResearchReport fetches one research report attached to an idea after checking access.
func (s *Service) GetIdeaResearchReport(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, ideaID id.IdeaID, reportID id.ReportID) (ResearchReport, error) {
	if workspaceID.IsZero() || ideaID.IsZero() || reportID.IsZero() {
		return ResearchReport{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID, idea ID, and report ID are required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return ResearchReport{}, err
	}
	report, err := s.store.GetIdeaResearchReport(ctx, workspaceID, ideaID, reportID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return ResearchReport{}, apperr.NotFound("REPORT_NOT_FOUND", "Research report not found for this idea.")
		}
		return ResearchReport{}, fmt.Errorf("get idea research report: %w", err)
	}
	return report, nil
}
