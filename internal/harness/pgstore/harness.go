package pgstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"solomast/internal/harness"
	"solomast/internal/harness/pgstore/dbgen"
	"solomast/internal/platform/id"
)

// CreateHarnessSession persists a new private harness conversation session.
func (s *Store) CreateHarnessSession(ctx context.Context, session harness.Session) (harness.Session, error) {
	row, err := s.q.CreateHarnessSession(ctx, dbgen.CreateHarnessSessionParams{
		WorkspaceID: session.WorkspaceID.String(),
		ID:          session.ID.String(),
		OwnerUserID: session.OwnerUserID.String(),
		Title:       session.Title,
		ModelID:     session.ModelID.String(),
		IdeaID:      optIdeaID(session.IdeaID),
		ProjectID:   optProjectID(session.ProjectID),
	})
	if err != nil {
		return harness.Session{}, err
	}
	return toHarnessSession(row), nil
}

// GetHarnessSession fetches a harness session scoped to workspaceID.
func (s *Store) GetHarnessSession(ctx context.Context, workspaceID id.WorkspaceID, sessionID id.ConversationID) (harness.Session, error) {
	row, err := s.q.GetHarnessSession(ctx, dbgen.GetHarnessSessionParams{
		WorkspaceID: workspaceID.String(),
		ID:          sessionID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return harness.Session{}, harness.ErrNotFound
		}
		return harness.Session{}, err
	}
	return toHarnessSession(row), nil
}

// ListHarnessSessionsForOwner lists private harness sessions owned by ownerID.
func (s *Store) ListHarnessSessionsForOwner(ctx context.Context, workspaceID id.WorkspaceID, ownerID id.UserID) ([]harness.Session, error) {
	rows, err := s.q.ListHarnessSessionsForOwner(ctx, dbgen.ListHarnessSessionsForOwnerParams{
		WorkspaceID: workspaceID.String(),
		OwnerUserID: ownerID.String(),
	})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	out := make([]harness.Session, 0, len(rows))
	for _, row := range rows {
		out = append(out, toHarnessSession(row))
	}
	return out, nil
}

// UpdateHarnessSessionModel updates the manually selected model on a session.
func (s *Store) UpdateHarnessSessionModel(ctx context.Context, workspaceID id.WorkspaceID, sessionID id.ConversationID, modelID id.ModelID) (harness.Session, error) {
	row, err := s.q.UpdateHarnessSessionModel(ctx, dbgen.UpdateHarnessSessionModelParams{
		WorkspaceID: workspaceID.String(),
		ID:          sessionID.String(),
		ModelID:     modelID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return harness.Session{}, harness.ErrNotFound
		}
		return harness.Session{}, err
	}
	return toHarnessSession(row), nil
}

// UpdateHarnessSessionCompaction updates the compacted summary and watermark seq.
func (s *Store) UpdateHarnessSessionCompaction(ctx context.Context, workspaceID id.WorkspaceID, sessionID id.ConversationID, summary string, beforeSeq int32) (harness.Session, error) {
	row, err := s.q.UpdateHarnessSessionCompaction(ctx, dbgen.UpdateHarnessSessionCompactionParams{
		WorkspaceID:        workspaceID.String(),
		ID:                 sessionID.String(),
		CompactedSummary:   summary,
		CompactedBeforeSeq: beforeSeq,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return harness.Session{}, harness.ErrNotFound
		}
		return harness.Session{}, err
	}
	return toHarnessSession(row), nil
}

// AddHarnessSessionTokens increments cumulative tokens recorded on a session.
func (s *Store) AddHarnessSessionTokens(ctx context.Context, workspaceID id.WorkspaceID, sessionID id.ConversationID, delta int64) (harness.Session, error) {
	row, err := s.q.AddHarnessSessionTokens(ctx, dbgen.AddHarnessSessionTokensParams{
		WorkspaceID: workspaceID.String(),
		ID:          sessionID.String(),
		TotalTokens: delta,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return harness.Session{}, harness.ErrNotFound
		}
		return harness.Session{}, err
	}
	return toHarnessSession(row), nil
}

// AppendHarnessMessage assigns the next monotonic sequence number and inserts a turn.
func (s *Store) AppendHarnessMessage(ctx context.Context, msg harness.SessionMessage) (harness.SessionMessage, error) {
	nextSeq, err := s.q.NextHarnessMessageSeq(ctx, dbgen.NextHarnessMessageSeqParams{
		WorkspaceID: msg.WorkspaceID.String(),
		SessionID:   msg.SessionID.String(),
	})
	if err != nil {
		return harness.SessionMessage{}, err
	}
	metaJSON := []byte("{}")
	if len(msg.Metadata) > 0 {
		encoded, mErr := json.Marshal(msg.Metadata)
		if mErr != nil {
			return harness.SessionMessage{}, fmt.Errorf("marshal harness message metadata: %w", mErr)
		}
		metaJSON = encoded
	}
	if msg.ID.IsZero() {
		msg.ID = id.NewMessage()
	}

	row, err := s.q.InsertHarnessMessage(ctx, dbgen.InsertHarnessMessageParams{
		WorkspaceID:   msg.WorkspaceID.String(),
		ID:            msg.ID.String(),
		SessionID:     msg.SessionID.String(),
		Seq:           nextSeq,
		Role:          msg.Role,
		Content:       msg.Content,
		ToolName:      msg.ToolName,
		ToolCallID:    msg.ToolCallID,
		ModelID:       optModelID(msg.ModelID),
		Pinned:        msg.Pinned,
		TokenEstimate: msg.TokenEstimate,
		Metadata:      metaJSON,
	})
	if err != nil {
		return harness.SessionMessage{}, err
	}
	return toHarnessMessage(row)
}

// ListHarnessMessages returns all messages of a session ordered chronologically.
func (s *Store) ListHarnessMessages(ctx context.Context, workspaceID id.WorkspaceID, sessionID id.ConversationID) ([]harness.SessionMessage, error) {
	rows, err := s.q.ListHarnessMessages(ctx, dbgen.ListHarnessMessagesParams{
		WorkspaceID: workspaceID.String(),
		SessionID:   sessionID.String(),
	})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	out := make([]harness.SessionMessage, 0, len(rows))
	for _, row := range rows {
		m, convErr := toHarnessMessage(row)
		if convErr != nil {
			return nil, convErr
		}
		out = append(out, m)
	}
	return out, nil
}

// InsertIdeaResearchReport persists a cited Markdown research report attached to an idea.
func (s *Store) InsertIdeaResearchReport(ctx context.Context, report harness.ResearchReport) (harness.ResearchReport, error) {
	sources := report.Sources
	if sources == nil {
		sources = []harness.ResearchSource{}
	}
	sourcesJSON, err := json.Marshal(sources)
	if err != nil {
		return harness.ResearchReport{}, fmt.Errorf("marshal research sources: %w", err)
	}
	openQs := report.OpenQuestions
	if openQs == nil {
		openQs = []string{}
	}
	openQsJSON, err := json.Marshal(openQs)
	if err != nil {
		return harness.ResearchReport{}, fmt.Errorf("marshal open questions: %w", err)
	}

	row, err := s.q.InsertIdeaResearchReport(ctx, dbgen.InsertIdeaResearchReportParams{
		WorkspaceID:   report.WorkspaceID.String(),
		ID:            report.ID.String(),
		IdeaID:        report.IdeaID.String(),
		SessionID:     optConversationID(report.SessionID),
		TaskID:        optTaskID(report.TaskID),
		OperationID:   optOperationID(report.OperationID),
		ActorID:       report.ActorID.String(),
		ModelID:       report.ModelID.String(),
		Mode:          string(report.Mode),
		Topic:         report.Topic,
		Question:      report.Question,
		Summary:       report.Summary,
		MarkdownBody:  report.MarkdownBody,
		Sources:       sourcesJSON,
		OpenQuestions: openQsJSON,
		StopReason:    string(report.StopReason),
	})
	if err != nil {
		return harness.ResearchReport{}, err
	}
	return toResearchReport(row)
}

// GetIdeaResearchReport fetches one saved research report scoped to workspaceID and ideaID.
func (s *Store) GetIdeaResearchReport(ctx context.Context, workspaceID id.WorkspaceID, ideaID id.IdeaID, reportID id.ReportID) (harness.ResearchReport, error) {
	row, err := s.q.GetIdeaResearchReport(ctx, dbgen.GetIdeaResearchReportParams{
		WorkspaceID: workspaceID.String(),
		IdeaID:      ideaID.String(),
		ID:          reportID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return harness.ResearchReport{}, harness.ErrNotFound
		}
		return harness.ResearchReport{}, err
	}
	return toResearchReport(row)
}

// ListIdeaResearchReports returns all saved research reports for an idea ordered newest first.
func (s *Store) ListIdeaResearchReports(ctx context.Context, workspaceID id.WorkspaceID, ideaID id.IdeaID) ([]harness.ResearchReport, error) {
	return listResearchReportsWith(ctx, s.q, workspaceID, ideaID)
}

// ListIdeaResearchReportsTx reads saved research reports inside an existing pgx transaction
// so idea-to-project conversion can carry all reports into project memory atomically.
func (s *Store) ListIdeaResearchReportsTx(ctx context.Context, tx pgx.Tx, workspaceID id.WorkspaceID, ideaID id.IdeaID) ([]harness.ResearchReport, error) {
	return listResearchReportsWith(ctx, s.q.WithTx(tx), workspaceID, ideaID)
}

func listResearchReportsWith(ctx context.Context, q *dbgen.Queries, workspaceID id.WorkspaceID, ideaID id.IdeaID) ([]harness.ResearchReport, error) {
	rows, err := q.ListIdeaResearchReports(ctx, dbgen.ListIdeaResearchReportsParams{
		WorkspaceID: workspaceID.String(),
		IdeaID:      ideaID.String(),
	})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	out := make([]harness.ResearchReport, 0, len(rows))
	for _, row := range rows {
		r, convErr := toResearchReport(row)
		if convErr != nil {
			return nil, convErr
		}
		out = append(out, r)
	}
	return out, nil
}

func toHarnessSession(row dbgen.HarnessHarnessSession) harness.Session {
	var ideaID id.IdeaID
	if row.IdeaID != nil {
		ideaID = id.IdeaID(*row.IdeaID)
	}
	var prjID id.ProjectID
	if row.ProjectID != nil {
		prjID = id.ProjectID(*row.ProjectID)
	}
	return harness.Session{
		ID:                 id.ConversationID(row.ID),
		WorkspaceID:        id.WorkspaceID(row.WorkspaceID),
		OwnerUserID:        id.UserID(row.OwnerUserID),
		Title:              row.Title,
		ModelID:            id.ModelID(row.ModelID),
		IdeaID:             ideaID,
		ProjectID:          prjID,
		CompactedSummary:   row.CompactedSummary,
		CompactedBeforeSeq: row.CompactedBeforeSeq,
		TotalTokens:        row.TotalTokens,
		CreatedAt:          row.CreatedAt,
		UpdatedAt:          row.UpdatedAt,
	}
}

func toHarnessMessage(row dbgen.HarnessHarnessMessage) (harness.SessionMessage, error) {
	meta := map[string]any{}
	if len(row.Metadata) > 0 {
		if err := json.Unmarshal(row.Metadata, &meta); err != nil {
			return harness.SessionMessage{}, fmt.Errorf("unmarshal harness message metadata: %w", err)
		}
	}
	var modelID id.ModelID
	if row.ModelID != nil {
		modelID = id.ModelID(*row.ModelID)
	}
	return harness.SessionMessage{
		ID:            id.MessageID(row.ID),
		WorkspaceID:   id.WorkspaceID(row.WorkspaceID),
		SessionID:     id.ConversationID(row.SessionID),
		Seq:           row.Seq,
		Role:          row.Role,
		Content:       row.Content,
		ToolName:      row.ToolName,
		ToolCallID:    row.ToolCallID,
		ModelID:       modelID,
		Pinned:        row.Pinned,
		TokenEstimate: row.TokenEstimate,
		Metadata:      meta,
		CreatedAt:     row.CreatedAt,
	}, nil
}

func toResearchReport(row dbgen.HarnessIdeaResearchReport) (harness.ResearchReport, error) {
	var sources []harness.ResearchSource
	if len(row.Sources) > 0 {
		if err := json.Unmarshal(row.Sources, &sources); err != nil {
			return harness.ResearchReport{}, fmt.Errorf("unmarshal research sources: %w", err)
		}
	}
	if sources == nil {
		sources = []harness.ResearchSource{}
	}
	var openQs []string
	if len(row.OpenQuestions) > 0 {
		if err := json.Unmarshal(row.OpenQuestions, &openQs); err != nil {
			return harness.ResearchReport{}, fmt.Errorf("unmarshal open questions: %w", err)
		}
	}
	if openQs == nil {
		openQs = []string{}
	}
	var sessID id.ConversationID
	if row.SessionID != nil {
		sessID = id.ConversationID(*row.SessionID)
	}
	var taskID id.TaskID
	if row.TaskID != nil {
		taskID = id.TaskID(*row.TaskID)
	}
	var opID id.OperationID
	if row.OperationID != nil {
		opID = id.OperationID(*row.OperationID)
	}
	return harness.ResearchReport{
		ID:            id.ReportID(row.ID),
		WorkspaceID:   id.WorkspaceID(row.WorkspaceID),
		IdeaID:        id.IdeaID(row.IdeaID),
		SessionID:     sessID,
		TaskID:        taskID,
		OperationID:   opID,
		ActorID:       id.UserID(row.ActorID),
		ModelID:       id.ModelID(row.ModelID),
		Mode:          harness.ResearchMode(row.Mode),
		Topic:         row.Topic,
		Question:      row.Question,
		Summary:       row.Summary,
		MarkdownBody:  row.MarkdownBody,
		Sources:       sources,
		OpenQuestions: openQs,
		StopReason:    harness.StopReason(row.StopReason),
		CreatedAt:     row.CreatedAt,
	}, nil
}

func optConversationID(v id.ConversationID) *string {
	if v.IsZero() {
		return nil
	}
	s := v.String()
	return &s
}

func optTaskID(v id.TaskID) *string {
	if v.IsZero() {
		return nil
	}
	s := v.String()
	return &s
}
