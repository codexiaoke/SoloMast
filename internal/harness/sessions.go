package harness

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/providers/llm"
)

const (
	defaultAutoCompactTokens  = 12_000
	defaultKeepRecentMessages = 6
	maxSessionTitleLen        = 160
	maxMessageContentLen      = 12_000
	systemPromptReadOnly      = "You are SoloMast Cloud Agent Harness, a read-only research and analysis assistant. You may only inspect authorized workspace ideas/projects, search public web information, and save cited Markdown research report drafts. You cannot run shell commands, deploy applications, restart containers, or modify server configurations; when asked to perform mutations, clearly provide an actionable recommendation instead."
)

// CreateSessionInput holds parameters for creating a private harness session.
type CreateSessionInput struct {
	ActorID     id.UserID
	WorkspaceID id.WorkspaceID
	Title       string
	ModelID     id.ModelID
	IdeaID      id.IdeaID
	ProjectID   id.ProjectID
}

// SessionDetail bundles a private harness session and its full ordered message log.
type SessionDetail struct {
	Session  Session
	Messages []SessionMessage
}

// SendMessageInput holds a user prompt turn inside an existing private harness session.
type SendMessageInput struct {
	ActorID     id.UserID
	WorkspaceID id.WorkspaceID
	SessionID   id.ConversationID
	Content     string
	Pinned      bool
	MaxSteps    int
	MaxTokens   int
}

// SendMessageResult returns the updated session and newly persisted user/assistant turns.
type SendMessageResult struct {
	Session          Session
	UserMessage      SessionMessage
	AssistantMessage SessionMessage
	StopReason       StopReason
	AutoCompacted    bool
}

// CreateSession creates a private user-owned harness conversation bound to a manually selected model.
func (s *Service) CreateSession(ctx context.Context, in CreateSessionInput) (Session, error) {
	if in.WorkspaceID.IsZero() || in.ModelID.IsZero() {
		return Session{}, apperr.InvalidArgument("INVALID_SESSION_INPUT", "Workspace ID and model ID are required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return Session{}, err
	}
	if _, err := s.ResolveAuthorizedModel(ctx, in.ActorID, in.WorkspaceID, in.ModelID); err != nil {
		return Session{}, err
	}

	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = "Cloud analysis session"
	}
	if len(title) > maxSessionTitleLen {
		title = strings.TrimSpace(title[:maxSessionTitleLen])
	}

	created, err := s.store.CreateHarnessSession(ctx, Session{
		ID:          id.NewConversation(),
		WorkspaceID: in.WorkspaceID,
		OwnerUserID: in.ActorID,
		Title:       title,
		ModelID:     in.ModelID,
		IdeaID:      in.IdeaID,
		ProjectID:   in.ProjectID,
	})
	if err != nil {
		return Session{}, fmt.Errorf("create harness session: %w", err)
	}
	return created, nil
}

// ListSessions returns only the caller's own private harness sessions in workspaceID.
func (s *Service) ListSessions(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) ([]Session, error) {
	if workspaceID.IsZero() {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return nil, err
	}
	items, err := s.store.ListHarnessSessionsForOwner(ctx, workspaceID, actorID)
	if err != nil {
		return nil, fmt.Errorf("list harness sessions: %w", err)
	}
	return items, nil
}

// GetSession returns one private harness session owned by actorID along with its full message history.
func (s *Service) GetSession(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, sessionID id.ConversationID) (SessionDetail, error) {
	session, err := s.loadOwnedSession(ctx, actorID, workspaceID, sessionID)
	if err != nil {
		return SessionDetail{}, err
	}
	messages, err := s.store.ListHarnessMessages(ctx, workspaceID, sessionID)
	if err != nil {
		return SessionDetail{}, fmt.Errorf("list harness messages: %w", err)
	}
	return SessionDetail{
		Session:  session,
		Messages: messages,
	}, nil
}

// SwitchSessionModel manually switches the session's active model while preserving
// all conversation history, pinned messages, and compacted summaries.
func (s *Service) SwitchSessionModel(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, sessionID id.ConversationID, modelID id.ModelID) (Session, error) {
	if _, err := s.loadOwnedSession(ctx, actorID, workspaceID, sessionID); err != nil {
		return Session{}, err
	}
	if _, err := s.ResolveAuthorizedModel(ctx, actorID, workspaceID, modelID); err != nil {
		return Session{}, err
	}
	updated, err := s.store.UpdateHarnessSessionModel(ctx, workspaceID, sessionID, modelID)
	if err != nil {
		return Session{}, fmt.Errorf("switch session model: %w", err)
	}
	return updated, nil
}

// CompactSession summarizes earlier unpinned messages into compacted_summary while
// keeping pinned messages and the latest keepRecent messages verbatim. Original
// messages remain stored in harness_messages for audit and lookup.
func (s *Service) CompactSession(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, sessionID id.ConversationID, keepRecent int) (Session, error) {
	session, err := s.loadOwnedSession(ctx, actorID, workspaceID, sessionID)
	if err != nil {
		return Session{}, err
	}
	if keepRecent <= 0 {
		keepRecent = defaultKeepRecentMessages
	}
	return s.compactSessionInternal(ctx, session, keepRecent)
}

// SendMessage appends a user turn, builds context (compacted summary + pinned turns +
// recent history), executes the bounded read-only tool loop, records usage, and
// auto-compacts when active context exceeds the compaction threshold.
func (s *Service) SendMessage(ctx context.Context, in SendMessageInput) (SendMessageResult, error) {
	content := strings.TrimSpace(in.Content)
	if content == "" || len(content) > maxMessageContentLen {
		return SendMessageResult{}, apperr.InvalidArgument("INVALID_MESSAGE_CONTENT", "Message content must be 1-12000 characters.")
	}

	session, err := s.loadOwnedSession(ctx, in.ActorID, in.WorkspaceID, in.SessionID)
	if err != nil {
		return SendMessageResult{}, err
	}
	// Validate model enablement and budget before appending a new user turn so
	// rejected calls never leave orphaned unanswered messages in session history.
	if _, err := s.ResolveAuthorizedModel(ctx, in.ActorID, in.WorkspaceID, session.ModelID); err != nil {
		return SendMessageResult{}, err
	}

	userMsg, err := s.store.AppendHarnessMessage(ctx, SessionMessage{
		ID:            id.NewMessage(),
		WorkspaceID:   in.WorkspaceID,
		SessionID:     session.ID,
		Role:          "user",
		Content:       sanitizeTextForLLM(content),
		ModelID:       session.ModelID,
		Pinned:        in.Pinned,
		TokenEstimate: int32(estimateTokens(content)), //nolint:gosec // content length <= 12000
	})
	if err != nil {
		return SendMessageResult{}, fmt.Errorf("append user message: %w", err)
	}

	history, err := s.store.ListHarnessMessages(ctx, in.WorkspaceID, session.ID)
	if err != nil {
		return SendMessageResult{}, fmt.Errorf("list session history: %w", err)
	}

	promptMsgs := buildPromptMessages(session, history, "")
	loopRes, err := s.runner.RunLoop(ctx, LoopRequest{
		ExecCtx: toolExecContext{
			WorkspaceID: in.WorkspaceID,
			ActorID:     in.ActorID,
			SessionID:   session.ID,
			ModelID:     session.ModelID,
			IdeaID:      session.IdeaID,
			ProjectID:   session.ProjectID,
			AllowReport: false,
		},
		Messages:  promptMsgs,
		MaxSteps:  in.MaxSteps,
		MaxTokens: in.MaxTokens,
	})
	if err != nil {
		return SendMessageResult{}, err
	}

	for _, tm := range loopRes.ToolMessages {
		tm.ID = id.NewMessage()
		tm.WorkspaceID = in.WorkspaceID
		tm.SessionID = session.ID
		if _, appendErr := s.store.AppendHarnessMessage(ctx, tm); appendErr != nil {
			return SendMessageResult{}, fmt.Errorf("append tool message: %w", appendErr)
		}
	}

	assistantContent := loopRes.Content
	if assistantContent == "" {
		assistantContent = fmt.Sprintf("Analysis stopped (%s).", loopRes.StopReason)
	}
	assistantMsg, err := s.store.AppendHarnessMessage(ctx, SessionMessage{
		ID:            id.NewMessage(),
		WorkspaceID:   in.WorkspaceID,
		SessionID:     session.ID,
		Role:          "assistant",
		Content:       assistantContent,
		ModelID:       session.ModelID,
		TokenEstimate: int32(estimateTokens(assistantContent)), //nolint:gosec // bounded by max response bytes
		Metadata: map[string]any{
			"stopReason": string(loopRes.StopReason),
			"steps":      loopRes.StepsExecuted,
		},
	})
	if err != nil {
		return SendMessageResult{}, fmt.Errorf("append assistant message: %w", err)
	}

	updatedSession, err := s.store.AddHarnessSessionTokens(ctx, in.WorkspaceID, session.ID, int64(loopRes.TotalTokens))
	if err != nil {
		return SendMessageResult{}, fmt.Errorf("update session tokens: %w", err)
	}

	// Trigger automatic compaction when active uncompacted message estimates exceed threshold.
	autoCompacted := false
	allMsgs, listErr := s.store.ListHarnessMessages(ctx, in.WorkspaceID, session.ID)
	if listErr == nil && activeContextTokens(updatedSession, allMsgs) >= s.autoCompactThreshold {
		if compacted, cErr := s.compactSessionInternal(ctx, updatedSession, defaultKeepRecentMessages); cErr == nil && compacted.CompactedBeforeSeq > updatedSession.CompactedBeforeSeq {
			updatedSession = compacted
			autoCompacted = true
		}
	}

	return SendMessageResult{
		Session:          updatedSession,
		UserMessage:      userMsg,
		AssistantMessage: assistantMsg,
		StopReason:       loopRes.StopReason,
		AutoCompacted:    autoCompacted,
	}, nil
}

func (s *Service) loadOwnedSession(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, sessionID id.ConversationID) (Session, error) {
	if workspaceID.IsZero() || sessionID.IsZero() {
		return Session{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and session ID are required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return Session{}, err
	}
	session, err := s.store.GetHarnessSession(ctx, workspaceID, sessionID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Session{}, apperr.NotFound("SESSION_NOT_FOUND", "Harness session not found.")
		}
		return Session{}, fmt.Errorf("load harness session: %w", err)
	}
	// Personal harness sessions are strictly private to their owner.
	if session.OwnerUserID != actorID {
		return Session{}, apperr.NotFound("SESSION_NOT_FOUND", "Harness session not found.")
	}
	return session, nil
}

func (s *Service) compactSessionInternal(ctx context.Context, session Session, keepRecent int) (Session, error) {
	messages, err := s.store.ListHarnessMessages(ctx, session.WorkspaceID, session.ID)
	if err != nil {
		return Session{}, fmt.Errorf("list messages for compaction: %w", err)
	}
	if len(messages) <= keepRecent {
		return session, nil
	}

	cutoffIdx := len(messages) - keepRecent
	cutoffSeq := messages[cutoffIdx-1].Seq
	if cutoffSeq <= session.CompactedBeforeSeq {
		return session, nil
	}

	var b strings.Builder
	if strings.TrimSpace(session.CompactedSummary) != "" {
		b.WriteString(strings.TrimSpace(session.CompactedSummary))
		b.WriteString("\n")
	}
	for _, msg := range messages[:cutoffIdx] {
		if msg.Seq <= session.CompactedBeforeSeq || msg.Pinned {
			continue
		}
		if msg.Role == "tool" {
			fmt.Fprintf(&b, "- [tool:%s] %s\n", msg.ToolName, truncateString(strings.TrimSpace(msg.Content), 140))
			continue
		}
		fmt.Fprintf(&b, "- [%s] %s\n", msg.Role, truncateString(strings.TrimSpace(msg.Content), 220))
	}

	summary := truncateString(strings.TrimSpace(b.String()), 6000)
	updated, err := s.store.UpdateHarnessSessionCompaction(ctx, session.WorkspaceID, session.ID, summary, cutoffSeq)
	if err != nil {
		return Session{}, fmt.Errorf("update session compaction: %w", err)
	}
	return updated, nil
}

func buildPromptMessages(session Session, history []SessionMessage, extraSystem string) []llm.Message {
	sysText := systemPromptReadOnly
	if extraSystem != "" {
		sysText += "\n\n" + extraSystem
	}
	if !session.IdeaID.IsZero() {
		sysText += fmt.Sprintf("\nContext ideaId: %s", session.IdeaID)
	}
	if !session.ProjectID.IsZero() {
		sysText += fmt.Sprintf("\nContext projectId: %s", session.ProjectID)
	}
	if strings.TrimSpace(session.CompactedSummary) != "" {
		sysText += "\n\nCompacted earlier conversation summary:\n" + session.CompactedSummary
	}

	out := []llm.Message{{Role: "system", Content: sysText}}
	for _, msg := range history {
		// Always include pinned messages and any message newer than the compaction watermark.
		if msg.Seq <= session.CompactedBeforeSeq && !msg.Pinned {
			continue
		}
		if msg.Role == "tool" {
			// Re-inject persisted tool observations as assistant notes so switching providers never breaks tool_call pairing.
			out = append(out, llm.Message{
				Role:    "assistant",
				Content: fmt.Sprintf("[Tool %s output] %s", msg.ToolName, msg.Content),
			})
			continue
		}
		out = append(out, llm.Message{
			Role:    msg.Role,
			Content: msg.Content,
		})
	}
	return out
}

func activeContextTokens(session Session, history []SessionMessage) int {
	total := estimateTokens(session.CompactedSummary)
	for _, msg := range history {
		if msg.Seq <= session.CompactedBeforeSeq && !msg.Pinned {
			continue
		}
		total += int(msg.TokenEstimate)
	}
	return total
}
