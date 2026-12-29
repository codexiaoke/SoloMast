package httpapi

import (
	"context"

	"solomast/internal/access"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// ListSecrets returns non-sensitive secret metadata visible to the authenticated caller.
func (h *apiHandler) ListSecrets(
	ctx context.Context,
	request generated.ListSecretsRequestObject,
) (generated.ListSecretsResponseObject, error) {
	svc, err := h.requireAccessService()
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

	var kind access.SecretKind
	if request.Params.Kind != nil {
		kind = access.SecretKind(*request.Params.Kind)
	}

	secrets, err := svc.ListSecrets(ctx, actor.UserID, wsID, kind)
	if err != nil {
		return nil, err
	}
	items := make([]generated.SecretSummary, 0, len(secrets))
	for _, sec := range secrets {
		items = append(items, toSecretSummaryDTO(sec))
	}
	return generated.ListSecrets200JSONResponse{Items: items}, nil
}

// CreateSecret seals a secret value at rest and returns metadata without plaintext.
func (h *apiHandler) CreateSecret(
	ctx context.Context,
	request generated.CreateSecretRequestObject,
) (generated.CreateSecretResponseObject, error) {
	svc, err := h.requireAccessService()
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

	created, err := svc.CreateSecret(ctx, access.CreateSecretInput{
		ActorID:     actor.UserID,
		WorkspaceID: wsID,
		Scope:       access.SecretScope(request.Body.Scope),
		Kind:        access.SecretKind(request.Body.Kind),
		Name:        request.Body.Name,
		Description: derefString(request.Body.Description),
		Value:       request.Body.Value,
		IPAddr:      requestMetaFromContext(ctx).IPAddr,
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateSecret201JSONResponse(toSecretSummaryDTO(created)), nil
}

// DeleteSecret removes an unused secret from the workspace vault.
func (h *apiHandler) DeleteSecret(
	ctx context.Context,
	request generated.DeleteSecretRequestObject,
) (generated.DeleteSecretResponseObject, error) {
	svc, err := h.requireAccessService()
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
	secretID, err := id.ParseSecret(request.SecretId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_SECRET_ID", "Invalid secret identifier.")
	}

	if err := svc.DeleteSecret(ctx, actor.UserID, wsID, secretID, requestMetaFromContext(ctx).IPAddr); err != nil {
		return nil, err
	}
	return generated.DeleteSecret204Response{}, nil
}

func toSecretSummaryDTO(sec access.SecretSummary) generated.SecretSummary {
	var ownerID *string
	if !sec.OwnerUserID.IsZero() {
		s := sec.OwnerUserID.String()
		ownerID = &s
	}
	return generated.SecretSummary{
		Id:          sec.ID.String(),
		WorkspaceId: sec.WorkspaceID.String(),
		Scope:       generated.SecretScope(sec.Scope),
		OwnerUserId: ownerID,
		Name:        sec.Name,
		Kind:        generated.SecretKind(sec.Kind),
		Description: sec.Description,
		Hint:        sec.Hint,
		CreatedBy:   sec.CreatedBy.String(),
		CreatedAt:   sec.CreatedAt,
		UpdatedAt:   sec.UpdatedAt,
	}
}
