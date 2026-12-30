package httpapi

import (
	"context"

	"solomast/internal/harness"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

func (h *apiHandler) requireHarnessService() (*harness.Service, error) {
	if h.harness == nil {
		return nil, apperr.Unavailable("HARNESS_UNAVAILABLE", "AI model service is not configured.", nil)
	}
	return h.harness, nil
}

// ListAIModels lists AI model profiles accessible to the caller in a workspace.
func (h *apiHandler) ListAIModels(
	ctx context.Context,
	request generated.ListAIModelsRequestObject,
) (generated.ListAIModelsResponseObject, error) {
	svc, err := h.requireHarnessService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}

	models, err := svc.ListModels(ctx, actor.UserID, wsID)
	if err != nil {
		return nil, err
	}
	items := make([]generated.AIModel, 0, len(models))
	for _, m := range models {
		items = append(items, toAIModelDTO(m))
	}
	return generated.ListAIModels200JSONResponse{Items: items}, nil
}

// CreateAIModel registers a new personal, team, or local AI model profile.
func (h *apiHandler) CreateAIModel(
	ctx context.Context,
	request generated.CreateAIModelRequestObject,
) (generated.CreateAIModelResponseObject, error) {
	svc, err := h.requireHarnessService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}

	var secretID id.SecretID
	if request.Body.SecretId != nil && *request.Body.SecretId != "" {
		secretID, err = id.ParseSecret(*request.Body.SecretId)
		if err != nil {
			return nil, apperr.InvalidArgument("INVALID_SECRET_ID", "Invalid secret identifier.")
		}
	}

	var budgetMicros *int64
	if request.Body.MonthlyBudgetUsd != nil {
		b := harness.USDToMicros(*request.Body.MonthlyBudgetUsd)
		budgetMicros = &b
	}

	var maxTokens int32
	if request.Body.MaxTokensPerRequest != nil {
		maxTokens = int32(*request.Body.MaxTokensPerRequest) //nolint:gosec // bounded in domain service to [64, 200000]
	}

	created, err := svc.CreateModel(ctx, harness.CreateModelInput{
		ActorID:               actor.UserID,
		WorkspaceID:           wsID,
		Name:                  request.Body.Name,
		Provider:              harness.Provider(request.Body.Provider),
		ModelName:             request.Body.ModelName,
		BaseURL:               derefString(request.Body.BaseUrl),
		AccessMode:            harness.AccessMode(request.Body.AccessMode),
		SecretID:              secretID,
		DeviceLabel:           derefString(request.Body.DeviceLabel),
		Enabled:               request.Body.Enabled,
		InputCostPer1MMicros:  harness.USDToMicros(derefFloat(request.Body.InputCostPer1mUsd)),
		OutputCostPer1MMicros: harness.USDToMicros(derefFloat(request.Body.OutputCostPer1mUsd)),
		CostKnown:             derefBool(request.Body.CostKnown),
		MonthlyBudgetMicros:   budgetMicros,
		MaxTokensPerRequest:   maxTokens,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateAIModel201JSONResponse(toAIModelDTO(created)), nil
}

// GetAIModel returns a single configured AI model profile.
func (h *apiHandler) GetAIModel(
	ctx context.Context,
	request generated.GetAIModelRequestObject,
) (generated.GetAIModelResponseObject, error) {
	svc, err := h.requireHarnessService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}
	modelID, err := id.ParseModel(request.ModelId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_MODEL_ID", "Invalid model identifier.")
	}

	model, err := svc.GetModel(ctx, actor.UserID, wsID, modelID)
	if err != nil {
		return nil, err
	}
	return generated.GetAIModel200JSONResponse(toAIModelDTO(model)), nil
}

// UpdateAIModel updates mutable fields on a configured AI model profile.
func (h *apiHandler) UpdateAIModel(
	ctx context.Context,
	request generated.UpdateAIModelRequestObject,
) (generated.UpdateAIModelResponseObject, error) {
	svc, err := h.requireHarnessService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}
	modelID, err := id.ParseModel(request.ModelId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_MODEL_ID", "Invalid model identifier.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}

	in := harness.UpdateModelInput{
		ActorID:     actor.UserID,
		WorkspaceID: wsID,
		ModelID:     modelID,
		Name:        request.Body.Name,
		ModelName:   request.Body.ModelName,
		BaseURL:     request.Body.BaseUrl,
		DeviceLabel: request.Body.DeviceLabel,
		Enabled:     request.Body.Enabled,
		CostKnown:   request.Body.CostKnown,
	}
	if request.Body.SecretId != nil {
		if *request.Body.SecretId == "" {
			in.ClearSecret = true
		} else {
			secID, parseErr := id.ParseSecret(*request.Body.SecretId)
			if parseErr != nil {
				return nil, apperr.InvalidArgument("INVALID_SECRET_ID", "Invalid secret identifier.")
			}
			in.SecretID = &secID
		}
	}
	if request.Body.InputCostPer1mUsd != nil {
		v := harness.USDToMicros(*request.Body.InputCostPer1mUsd)
		in.InputCostPer1MMicros = &v
	}
	if request.Body.OutputCostPer1mUsd != nil {
		v := harness.USDToMicros(*request.Body.OutputCostPer1mUsd)
		in.OutputCostPer1MMicros = &v
	}
	if request.Body.MonthlyBudgetUsd != nil {
		v := harness.USDToMicros(*request.Body.MonthlyBudgetUsd)
		in.MonthlyBudgetMicros = &v
	}
	if request.Body.MaxTokensPerRequest != nil {
		v := int32(*request.Body.MaxTokensPerRequest) //nolint:gosec // bounded in domain service to [64, 200000]
		in.MaxTokensPerRequest = &v
	}

	updated, err := svc.UpdateModel(ctx, in)
	if err != nil {
		return nil, err
	}
	return generated.UpdateAIModel200JSONResponse(toAIModelDTO(updated)), nil
}

// DeleteAIModel deletes an AI model profile from the workspace.
func (h *apiHandler) DeleteAIModel(
	ctx context.Context,
	request generated.DeleteAIModelRequestObject,
) (generated.DeleteAIModelResponseObject, error) {
	svc, err := h.requireHarnessService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}
	modelID, err := id.ParseModel(request.ModelId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_MODEL_ID", "Invalid model identifier.")
	}

	if err := svc.DeleteModel(ctx, actor.UserID, wsID, modelID); err != nil {
		return nil, err
	}
	return generated.DeleteAIModel204Response{}, nil
}

// ProbeAIModel performs a read-only upstream connectivity and latency check for a configured model.
func (h *apiHandler) ProbeAIModel(
	ctx context.Context,
	request generated.ProbeAIModelRequestObject,
) (generated.ProbeAIModelResponseObject, error) {
	svc, err := h.requireHarnessService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}
	modelID, err := id.ParseModel(request.ModelId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_MODEL_ID", "Invalid model identifier.")
	}

	res, err := svc.ProbeModel(ctx, actor.UserID, wsID, modelID)
	if err != nil {
		return nil, err
	}
	return generated.ProbeAIModel200JSONResponse{
		Ok:         res.OK,
		StatusCode: res.StatusCode,
		LatencyMs:  int(res.LatencyMs),
		Message:    res.Message,
		CheckedAt:  res.CheckedAt,
	}, nil
}

// GetAIUsageSummary aggregates workspace token usage and estimated costs.
func (h *apiHandler) GetAIUsageSummary(
	ctx context.Context,
	request generated.GetAIUsageSummaryRequestObject,
) (generated.GetAIUsageSummaryResponseObject, error) {
	svc, err := h.requireHarnessService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace identifier.")
	}

	var modelID id.ModelID
	if request.Params.ModelId != nil && *request.Params.ModelId != "" {
		modelID, err = id.ParseModel(*request.Params.ModelId)
		if err != nil {
			return nil, apperr.InvalidArgument("INVALID_MODEL_ID", "Invalid model identifier.")
		}
	}
	var projectID id.ProjectID
	if request.Params.ProjectId != nil && *request.Params.ProjectId != "" {
		projectID, err = id.ParseProject(*request.Params.ProjectId)
		if err != nil {
			return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project identifier.")
		}
	}
	var ideaID id.IdeaID
	if request.Params.IdeaId != nil && *request.Params.IdeaId != "" {
		ideaID, err = id.ParseIdea(*request.Params.IdeaId)
		if err != nil {
			return nil, apperr.InvalidArgument("INVALID_IDEA_ID", "Invalid idea identifier.")
		}
	}

	summary, err := svc.GetUsageSummary(ctx, actor.UserID, harness.UsageFilter{
		WorkspaceID: wsID,
		ModelID:     modelID,
		ProjectID:   projectID,
		IdeaID:      ideaID,
		From:        request.Params.From,
		To:          request.Params.To,
	})
	if err != nil {
		return nil, err
	}

	var totalCost *float64
	if summary.EstimatedCostMicros != nil {
		v := harness.MicrosToUSD(*summary.EstimatedCostMicros)
		totalCost = &v
	}

	byModel := make([]generated.AIModelUsageBreakdown, 0, len(summary.ByModel))
	for _, row := range summary.ByModel {
		var modelCost *float64
		if row.RequestCount > row.UnknownCostRequests {
			v := harness.MicrosToUSD(row.KnownCostMicros)
			modelCost = &v
		}
		byModel = append(byModel, generated.AIModelUsageBreakdown{
			ModelId:             row.ModelID.String(),
			Provider:            row.Provider,
			ModelName:           row.ModelName,
			RequestCount:        int(row.RequestCount),
			InputTokens:         int(row.InputTokens),
			OutputTokens:        int(row.OutputTokens),
			TotalTokens:         int(row.TotalTokens),
			EstimatedCostUsd:    modelCost,
			UnknownCostRequests: int(row.UnknownCostRequests),
		})
	}

	return generated.GetAIUsageSummary200JSONResponse{
		TotalRequests:       int(summary.TotalRequests),
		InputTokens:         int(summary.InputTokens),
		OutputTokens:        int(summary.OutputTokens),
		TotalTokens:         int(summary.TotalTokens),
		EstimatedCostUsd:    totalCost,
		UnknownCostRequests: int(summary.UnknownCostRequests),
		ByModel:             byModel,
	}, nil
}

func toAIModelDTO(m harness.AIModel) generated.AIModel {
	var ownerID, secretID *string
	if !m.OwnerUserID.IsZero() {
		s := m.OwnerUserID.String()
		ownerID = &s
	}
	if !m.SecretID.IsZero() {
		s := m.SecretID.String()
		secretID = &s
	}
	var budget *float64
	if m.MonthlyBudgetMicros != nil {
		v := harness.MicrosToUSD(*m.MonthlyBudgetMicros)
		budget = &v
	}
	return generated.AIModel{
		Id:                  m.ID.String(),
		WorkspaceId:         m.WorkspaceID.String(),
		Name:                m.Name,
		Provider:            generated.AIModelProvider(m.Provider),
		ModelName:           m.ModelName,
		BaseUrl:             m.BaseURL,
		AccessMode:          generated.AIModelAccessMode(m.AccessMode),
		OwnerUserId:         ownerID,
		SecretId:            secretID,
		DeviceLabel:         m.DeviceLabel,
		Enabled:             m.Enabled,
		InputCostPer1mUsd:   harness.MicrosToUSD(m.InputCostPer1MMicros),
		OutputCostPer1mUsd:  harness.MicrosToUSD(m.OutputCostPer1MMicros),
		CostKnown:           m.CostKnown,
		MonthlyBudgetUsd:    budget,
		MaxTokensPerRequest: int(m.MaxTokensPerRequest),
		CreatedBy:           m.CreatedBy.String(),
		CreatedAt:           m.CreatedAt,
		UpdatedAt:           m.UpdatedAt,
	}
}

func derefFloat(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}
