// Package pgstore implements the harness domain Store interface against
// PostgreSQL 17 using sqlc-generated workspace-scoped queries.
package pgstore

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/harness"
	"solomast/internal/harness/pgstore/dbgen"
	"solomast/internal/platform/id"
)

// Store implements harness.Store backed by a shared PostgreSQL 17 connection pool.
type Store struct {
	q *dbgen.Queries
}

// New constructs a PostgreSQL-backed harness Store.
func New(pool *pgxpool.Pool) *Store {
	return &Store{q: dbgen.New(pool)}
}

// CreateAIModel inserts a workspace-scoped AI model profile.
func (s *Store) CreateAIModel(ctx context.Context, model harness.AIModel) (harness.AIModel, error) {
	row, err := s.q.CreateAIModel(ctx, dbgen.CreateAIModelParams{
		WorkspaceID:           model.WorkspaceID.String(),
		ID:                    model.ID.String(),
		Name:                  model.Name,
		Provider:              string(model.Provider),
		ModelName:             model.ModelName,
		BaseUrl:               model.BaseURL,
		AccessMode:            string(model.AccessMode),
		OwnerUserID:           optUserID(model.OwnerUserID),
		SecretID:              optSecretID(model.SecretID),
		DeviceLabel:           model.DeviceLabel,
		Enabled:               model.Enabled,
		InputCostPer1mMicros:  model.InputCostPer1MMicros,
		OutputCostPer1mMicros: model.OutputCostPer1MMicros,
		CostKnown:             model.CostKnown,
		MonthlyBudgetMicros:   model.MonthlyBudgetMicros,
		MaxTokensPerRequest:   model.MaxTokensPerRequest,
		CreatedBy:             model.CreatedBy.String(),
	})
	if err != nil {
		return harness.AIModel{}, err
	}
	return toAIModel(row), nil
}

// GetAIModel fetches a single AI model profile scoped to workspaceID.
func (s *Store) GetAIModel(ctx context.Context, workspaceID id.WorkspaceID, modelID id.ModelID) (harness.AIModel, error) {
	row, err := s.q.GetAIModel(ctx, dbgen.GetAIModelParams{
		WorkspaceID: workspaceID.String(),
		ID:          modelID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return harness.AIModel{}, harness.ErrNotFound
		}
		return harness.AIModel{}, err
	}
	return toAIModel(row), nil
}

// ListAIModelsVisibleToUser returns shared/local models plus userID's personal models.
func (s *Store) ListAIModelsVisibleToUser(ctx context.Context, workspaceID id.WorkspaceID, userID id.UserID) ([]harness.AIModel, error) {
	uid := userID.String()
	rows, err := s.q.ListAIModelsVisibleToUser(ctx, dbgen.ListAIModelsVisibleToUserParams{
		WorkspaceID: workspaceID.String(),
		OwnerUserID: &uid,
	})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	out := make([]harness.AIModel, 0, len(rows))
	for _, row := range rows {
		out = append(out, toAIModel(row))
	}
	return out, nil
}

// UpdateAIModel persists mutable fields on a workspace-scoped AI model profile.
func (s *Store) UpdateAIModel(ctx context.Context, model harness.AIModel) (harness.AIModel, error) {
	row, err := s.q.UpdateAIModel(ctx, dbgen.UpdateAIModelParams{
		WorkspaceID:           model.WorkspaceID.String(),
		ID:                    model.ID.String(),
		Name:                  model.Name,
		ModelName:             model.ModelName,
		BaseUrl:               model.BaseURL,
		SecretID:              optSecretID(model.SecretID),
		DeviceLabel:           model.DeviceLabel,
		Enabled:               model.Enabled,
		InputCostPer1mMicros:  model.InputCostPer1MMicros,
		OutputCostPer1mMicros: model.OutputCostPer1MMicros,
		CostKnown:             model.CostKnown,
		MonthlyBudgetMicros:   model.MonthlyBudgetMicros,
		MaxTokensPerRequest:   model.MaxTokensPerRequest,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return harness.AIModel{}, harness.ErrNotFound
		}
		return harness.AIModel{}, err
	}
	return toAIModel(row), nil
}

// DeleteAIModel deletes a workspace-scoped AI model profile.
func (s *Store) DeleteAIModel(ctx context.Context, workspaceID id.WorkspaceID, modelID id.ModelID) (bool, error) {
	n, err := s.q.DeleteAIModel(ctx, dbgen.DeleteAIModelParams{
		WorkspaceID: workspaceID.String(),
		ID:          modelID.String(),
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// InsertAIUsageRecord persists one workspace-scoped token/cost usage record.
func (s *Store) InsertAIUsageRecord(ctx context.Context, rec harness.UsageRecord) (harness.UsageRecord, error) {
	row, err := s.q.InsertAIUsageRecord(ctx, dbgen.InsertAIUsageRecordParams{
		WorkspaceID:         rec.WorkspaceID.String(),
		ID:                  rec.ID.String(),
		ModelID:             rec.ModelID.String(),
		ActorID:             rec.ActorID.String(),
		OperationID:         optOperationID(rec.OperationID),
		ProjectID:           optProjectID(rec.ProjectID),
		IdeaID:              optIdeaID(rec.IdeaID),
		Provider:            string(rec.Provider),
		ModelName:           rec.ModelName,
		InputTokens:         rec.InputTokens,
		OutputTokens:        rec.OutputTokens,
		TotalTokens:         rec.TotalTokens,
		EstimatedCostMicros: rec.EstimatedCostMicros,
		CostBasis:           string(rec.CostBasis),
		CreatedAt:           rec.CreatedAt,
	})
	if err != nil {
		return harness.UsageRecord{}, err
	}
	return toUsageRecord(row), nil
}

// SumModelSpendMicrosSince sums known estimated spend in microdollars for one model since since.
func (s *Store) SumModelSpendMicrosSince(ctx context.Context, workspaceID id.WorkspaceID, modelID id.ModelID, since time.Time) (int64, error) {
	return s.q.SumModelSpendMicrosSince(ctx, dbgen.SumModelSpendMicrosSinceParams{
		WorkspaceID: workspaceID.String(),
		ModelID:     modelID.String(),
		CreatedAt:   since,
	})
}

// SummarizeAIUsageByModel aggregates token counts and known/unknown costs per model.
func (s *Store) SummarizeAIUsageByModel(ctx context.Context, filter harness.UsageFilter) ([]harness.ModelUsageBreakdown, error) {
	rows, err := s.q.SummarizeAIUsageByModel(ctx, dbgen.SummarizeAIUsageByModelParams{
		WorkspaceID: filter.WorkspaceID.String(),
		ModelID:     optModelID(filter.ModelID),
		ProjectID:   optProjectID(filter.ProjectID),
		IdeaID:      optIdeaID(filter.IdeaID),
		FromTime:    filter.From,
		ToTime:      filter.To,
	})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	out := make([]harness.ModelUsageBreakdown, 0, len(rows))
	for _, row := range rows {
		out = append(out, harness.ModelUsageBreakdown{
			ModelID:             id.ModelID(row.ModelID),
			Provider:            row.Provider,
			ModelName:           row.ModelName,
			RequestCount:        row.RequestCount,
			InputTokens:         row.InputTokens,
			OutputTokens:        row.OutputTokens,
			TotalTokens:         row.TotalTokens,
			KnownCostMicros:     row.KnownCostMicros,
			UnknownCostRequests: row.UnknownCostRequests,
		})
	}
	return out, nil
}

func toAIModel(row dbgen.HarnessAiModel) harness.AIModel {
	var ownerID id.UserID
	if row.OwnerUserID != nil {
		ownerID = id.UserID(*row.OwnerUserID)
	}
	var secretID id.SecretID
	if row.SecretID != nil {
		secretID = id.SecretID(*row.SecretID)
	}
	return harness.AIModel{
		ID:                    id.ModelID(row.ID),
		WorkspaceID:           id.WorkspaceID(row.WorkspaceID),
		Name:                  row.Name,
		Provider:              harness.Provider(row.Provider),
		ModelName:             row.ModelName,
		BaseURL:               row.BaseUrl,
		AccessMode:            harness.AccessMode(row.AccessMode),
		OwnerUserID:           ownerID,
		SecretID:              secretID,
		DeviceLabel:           row.DeviceLabel,
		Enabled:               row.Enabled,
		InputCostPer1MMicros:  row.InputCostPer1mMicros,
		OutputCostPer1MMicros: row.OutputCostPer1mMicros,
		CostKnown:             row.CostKnown,
		MonthlyBudgetMicros:   row.MonthlyBudgetMicros,
		MaxTokensPerRequest:   row.MaxTokensPerRequest,
		CreatedBy:             id.UserID(row.CreatedBy),
		CreatedAt:             row.CreatedAt,
		UpdatedAt:             row.UpdatedAt,
	}
}

func toUsageRecord(row dbgen.HarnessAiUsageRecord) harness.UsageRecord {
	var opID id.OperationID
	if row.OperationID != nil {
		opID = id.OperationID(*row.OperationID)
	}
	var prjID id.ProjectID
	if row.ProjectID != nil {
		prjID = id.ProjectID(*row.ProjectID)
	}
	var ideaID id.IdeaID
	if row.IdeaID != nil {
		ideaID = id.IdeaID(*row.IdeaID)
	}
	return harness.UsageRecord{
		ID:                  id.UsageID(row.ID),
		WorkspaceID:         id.WorkspaceID(row.WorkspaceID),
		ModelID:             id.ModelID(row.ModelID),
		ActorID:             id.UserID(row.ActorID),
		OperationID:         opID,
		ProjectID:           prjID,
		IdeaID:              ideaID,
		Provider:            harness.Provider(row.Provider),
		ModelName:           row.ModelName,
		InputTokens:         row.InputTokens,
		OutputTokens:        row.OutputTokens,
		TotalTokens:         row.TotalTokens,
		EstimatedCostMicros: row.EstimatedCostMicros,
		CostBasis:           harness.CostBasis(row.CostBasis),
		CreatedAt:           row.CreatedAt,
	}
}

func optUserID(v id.UserID) *string {
	if v.IsZero() {
		return nil
	}
	s := v.String()
	return &s
}

func optSecretID(v id.SecretID) *string {
	if v.IsZero() {
		return nil
	}
	s := v.String()
	return &s
}

func optModelID(v id.ModelID) *string {
	if v.IsZero() {
		return nil
	}
	s := v.String()
	return &s
}

func optProjectID(v id.ProjectID) *string {
	if v.IsZero() {
		return nil
	}
	s := v.String()
	return &s
}

func optIdeaID(v id.IdeaID) *string {
	if v.IsZero() {
		return nil
	}
	s := v.String()
	return &s
}

func optOperationID(v id.OperationID) *string {
	if v.IsZero() {
		return nil
	}
	s := v.String()
	return &s
}
