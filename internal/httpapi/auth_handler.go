package httpapi

import (
	"context"

	"solomast/internal/access"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

func (h *apiHandler) requireAccessService() (*access.Service, error) {
	if h.access == nil {
		return nil, apperr.Unavailable("AUTH_UNAVAILABLE", "Authentication service is not configured.", nil)
	}
	return h.access, nil
}

// GetBootstrapStatus reports whether initial administrator bootstrap has completed.
func (h *apiHandler) GetBootstrapStatus(
	ctx context.Context,
	_ generated.GetBootstrapStatusRequestObject,
) (generated.GetBootstrapStatusResponseObject, error) {
	svc, err := h.requireAccessService()
	if err != nil {
		return nil, err
	}
	status, err := svc.GetBootstrapStatus(ctx)
	if err != nil {
		return nil, err
	}
	return generated.GetBootstrapStatus200JSONResponse{
		Bootstrapped:         status.Bootstrapped,
		AdminEntryConfigured: status.AdminEntryConfigured,
	}, nil
}

// BootstrapAdmin initializes the first super administrator, personal workspace,
// secure entry path, and initial HttpOnly session cookie.
func (h *apiHandler) BootstrapAdmin(
	ctx context.Context,
	request generated.BootstrapAdminRequestObject,
) (generated.BootstrapAdminResponseObject, error) {
	svc, err := h.requireAccessService()
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}

	res, err := svc.Bootstrap(ctx, access.BootstrapInput{
		Username:       request.Body.Username,
		Password:       request.Body.Password,
		DisplayName:    derefString(request.Body.DisplayName),
		WorkspaceName:  derefString(request.Body.WorkspaceName),
		AdminEntryPath: derefString(request.Body.AdminEntryPath),
		Meta:           requestMetaFromContext(ctx),
	})
	if err != nil {
		return nil, err
	}

	setSessionCookie(ctx, res.RawSessionToken, res.Session.ExpiresAt)
	return generated.BootstrapAdmin201JSONResponse{
		User:             toAuthUserDTO(res.User, res.TOTPEnabled),
		DefaultWorkspace: toWorkspaceDTO(res.DefaultWorkspace),
		AdminEntryPath:   res.AdminEntryPath,
		Session:          toAuthSessionDTO(res.Session, true),
	}, nil
}

// LoginWithPassword verifies credentials and either issues a session cookie or
// starts a short-lived TOTP verification challenge.
func (h *apiHandler) LoginWithPassword(
	ctx context.Context,
	request generated.LoginWithPasswordRequestObject,
) (generated.LoginWithPasswordResponseObject, error) {
	svc, err := h.requireAccessService()
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}

	res, err := svc.Login(ctx, access.LoginInput{
		Username: request.Body.Username,
		Password: request.Body.Password,
		Meta:     requestMetaFromContext(ctx),
	})
	if err != nil {
		return nil, err
	}

	if res.Status == access.LoginStatusTOTPRequired {
		token := res.TOTPChallengeToken
		expiresAt := res.ChallengeExpiresAt
		return generated.LoginWithPassword200JSONResponse{
			Status:             generated.TotpRequired,
			TotpChallengeToken: &token,
			ChallengeExpiresAt: &expiresAt,
		}, nil
	}

	setSessionCookie(ctx, res.RawSessionToken, res.Session.ExpiresAt)
	userDTO := toAuthUserDTO(res.User, res.TOTPEnabled)
	sessionDTO := toAuthSessionDTO(res.Session, true)
	defaultWSID := res.DefaultWorkspaceID.String()

	return generated.LoginWithPassword200JSONResponse{
		Status:             generated.Authenticated,
		User:               &userDTO,
		DefaultWorkspaceId: &defaultWSID,
		Session:            &sessionDTO,
	}, nil
}

// VerifyLoginTotp completes a TOTP login challenge and sets the HttpOnly session cookie.
func (h *apiHandler) VerifyLoginTotp(
	ctx context.Context,
	request generated.VerifyLoginTotpRequestObject,
) (generated.VerifyLoginTotpResponseObject, error) {
	svc, err := h.requireAccessService()
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}

	res, err := svc.VerifyLoginTOTP(ctx, access.VerifyTOTPInput{
		ChallengeToken: request.Body.ChallengeToken,
		Code:           request.Body.Code,
		Meta:           requestMetaFromContext(ctx),
	})
	if err != nil {
		return nil, err
	}

	setSessionCookie(ctx, res.RawSessionToken, res.Session.ExpiresAt)
	return generated.VerifyLoginTotp200JSONResponse{
		User:               toAuthUserDTO(res.User, res.TOTPEnabled),
		DefaultWorkspaceId: res.DefaultWorkspaceID.String(),
		Session:            toAuthSessionDTO(res.Session, true),
	}, nil
}

// Logout revokes the caller's active session and clears the session cookie.
func (h *apiHandler) Logout(
	ctx context.Context,
	_ generated.LogoutRequestObject,
) (generated.LogoutResponseObject, error) {
	svc, err := h.requireAccessService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	if err := svc.Logout(ctx, actor, requestMetaFromContext(ctx)); err != nil {
		return nil, err
	}
	clearSessionCookie(ctx)
	return generated.Logout204Response{}, nil
}

// GetAuthMe returns the authenticated user profile, TOTP state, and default workspace.
func (h *apiHandler) GetAuthMe(
	ctx context.Context,
	_ generated.GetAuthMeRequestObject,
) (generated.GetAuthMeResponseObject, error) {
	svc, err := h.requireAccessService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	res, err := svc.GetAuthMe(ctx, actor)
	if err != nil {
		return nil, err
	}

	var entryPath *string
	if res.AdminEntryPath != "" {
		v := res.AdminEntryPath
		entryPath = &v
	}

	return generated.GetAuthMe200JSONResponse{
		User:             toAuthUserDTO(res.User, res.TOTPEnabled),
		TotpEnabled:      res.TOTPEnabled,
		DefaultWorkspace: toWorkspaceDTO(res.DefaultWorkspace),
		CurrentSessionId: res.CurrentSessionID.String(),
		AdminEntryPath:   entryPath,
	}, nil
}

// SetupTotp starts a pending TOTP enrollment for the current user.
func (h *apiHandler) SetupTotp(
	ctx context.Context,
	_ generated.SetupTotpRequestObject,
) (generated.SetupTotpResponseObject, error) {
	svc, err := h.requireAccessService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	res, err := svc.SetupTOTP(ctx, actor, requestMetaFromContext(ctx))
	if err != nil {
		return nil, err
	}
	return generated.SetupTotp200JSONResponse{
		Secret:      res.Secret,
		OtpauthUri:  res.OtpauthURI,
		Issuer:      res.Issuer,
		AccountName: res.AccountName,
	}, nil
}

// ConfirmTotp confirms pending TOTP enrollment and returns one-time recovery codes.
func (h *apiHandler) ConfirmTotp(
	ctx context.Context,
	request generated.ConfirmTotpRequestObject,
) (generated.ConfirmTotpResponseObject, error) {
	svc, err := h.requireAccessService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}

	res, err := svc.ConfirmTOTP(ctx, actor, request.Body.Code, requestMetaFromContext(ctx))
	if err != nil {
		return nil, err
	}
	return generated.ConfirmTotp200JSONResponse{
		Enabled:       res.Enabled,
		ConfirmedAt:   res.ConfirmedAt,
		RecoveryCodes: res.RecoveryCodes,
	}, nil
}

// DisableTotp removes TOTP protection after verifying the user's password.
func (h *apiHandler) DisableTotp(
	ctx context.Context,
	request generated.DisableTotpRequestObject,
) (generated.DisableTotpResponseObject, error) {
	svc, err := h.requireAccessService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}

	if err := svc.DisableTOTP(ctx, actor, access.DisableTOTPInput{
		Password: request.Body.Password,
		Code:     derefString(request.Body.Code),
		Meta:     requestMetaFromContext(ctx),
	}); err != nil {
		return nil, err
	}
	return generated.DisableTotp204Response{}, nil
}

// ListAuthSessions returns all active login sessions for the authenticated user.
func (h *apiHandler) ListAuthSessions(
	ctx context.Context,
	_ generated.ListAuthSessionsRequestObject,
) (generated.ListAuthSessionsResponseObject, error) {
	svc, err := h.requireAccessService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	sessions, err := svc.ListSessions(ctx, actor)
	if err != nil {
		return nil, err
	}
	items := make([]generated.AuthSession, 0, len(sessions))
	for _, s := range sessions {
		items = append(items, toAuthSessionDTO(s.Session, s.Current))
	}
	return generated.ListAuthSessions200JSONResponse{Items: items}, nil
}

// RevokeAuthSession revokes a specific session belonging to the current user.
func (h *apiHandler) RevokeAuthSession(
	ctx context.Context,
	request generated.RevokeAuthSessionRequestObject,
) (generated.RevokeAuthSessionResponseObject, error) {
	svc, err := h.requireAccessService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	sessionID, err := id.ParseSession(request.SessionId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_SESSION_ID", "Invalid session identifier.")
	}
	if err := svc.RevokeSession(ctx, actor, sessionID, requestMetaFromContext(ctx)); err != nil {
		return nil, err
	}
	if sessionID == actor.SessionID {
		clearSessionCookie(ctx)
	}
	return generated.RevokeAuthSession204Response{}, nil
}

// ListWorkspaces lists all workspaces the authenticated user is a member of.
func (h *apiHandler) ListWorkspaces(
	ctx context.Context,
	_ generated.ListWorkspacesRequestObject,
) (generated.ListWorkspacesResponseObject, error) {
	svc, err := h.requireAccessService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	workspaces, err := svc.ListWorkspaces(ctx, actor)
	if err != nil {
		return nil, err
	}
	items := make([]generated.Workspace, 0, len(workspaces))
	for _, ws := range workspaces {
		items = append(items, toWorkspaceDTO(ws))
	}
	return generated.ListWorkspaces200JSONResponse{Items: items}, nil
}

// ChangePassword verifies the current password, updates the hash, and optionally revokes other sessions.
func (h *apiHandler) ChangePassword(
	ctx context.Context,
	request generated.ChangePasswordRequestObject,
) (generated.ChangePasswordResponseObject, error) {
	svc, err := h.requireAccessService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	if request.Body == nil {
		return nil, apperr.InvalidArgument("INVALID_REQUEST", "Request body is required.")
	}
	revokeOthers := true
	if request.Body.RevokeOtherSessions != nil {
		revokeOthers = *request.Body.RevokeOtherSessions
	}
	res, err := svc.ChangePassword(ctx, actor, access.ChangePasswordInput{
		CurrentPassword:    request.Body.CurrentPassword,
		NewPassword:        request.Body.NewPassword,
		RevokeOtherSession: revokeOthers,
		Meta:               requestMetaFromContext(ctx),
	})
	if err != nil {
		return nil, err
	}
	return generated.ChangePassword200JSONResponse{
		RevokedOtherSessions: res.RevokedOtherSessions,
	}, nil
}

// ListAuditLogs returns paginated redacted security audit log entries for a workspace.
func (h *apiHandler) ListAuditLogs(
	ctx context.Context,
	request generated.ListAuditLogsRequestObject,
) (generated.ListAuditLogsResponseObject, error) {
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
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace.")
	}
	filter := access.ListAuditLogsFilter{
		WorkspaceID:  wsID,
		ActionPrefix: derefString(request.Params.ActionPrefix),
		Query:        derefString(request.Params.Q),
		Limit:        derefInt(request.Params.Limit),
		Offset:       derefInt(request.Params.Offset),
	}
	if request.Params.Result != nil {
		r := access.AuditResult(*request.Params.Result)
		filter.Result = &r
	}
	page, err := svc.ListAuditLogs(ctx, actor, filter)
	if err != nil {
		return nil, err
	}
	items := make([]generated.AuditLogEntry, len(page.Items))
	for i, entry := range page.Items {
		details := entry.Details
		if details == nil {
			details = map[string]any{}
		}
		dto := generated.AuditLogEntry{
			Id:         entry.ID.String(),
			Action:     entry.Action,
			TargetType: entry.TargetType,
			TargetId:   entry.TargetID,
			Result:     generated.AuditResult(entry.Result),
			IpAddr:     entry.IPAddr,
			Details:    details,
			CreatedAt:  entry.CreatedAt,
		}
		if !entry.WorkspaceID.IsZero() {
			s := entry.WorkspaceID.String()
			dto.WorkspaceId = &s
		}
		if !entry.OperationID.IsZero() {
			s := entry.OperationID.String()
			dto.OperationId = &s
		}
		if !entry.ActorID.IsZero() {
			s := entry.ActorID.String()
			dto.ActorId = &s
		}
		if entry.ActorUsername != "" {
			s := entry.ActorUsername
			dto.ActorUsername = &s
		}
		if entry.ActorDisplayName != "" {
			s := entry.ActorDisplayName
			dto.ActorDisplayName = &s
		}
		items[i] = dto
	}
	return generated.ListAuditLogs200JSONResponse{
		Items:  items,
		Total:  page.Total,
		Limit:  page.Limit,
		Offset: page.Offset,
	}, nil
}

func toAuthUserDTO(u access.User, totpEnabled bool) generated.AuthUser {
	mustChange := u.MustChangePassword
	return generated.AuthUser{
		Id:                 u.ID.String(),
		Username:           u.Username,
		DisplayName:        u.DisplayName,
		Role:               generated.UserRole(u.Role),
		IsActive:           u.IsActive,
		ExpiresAt:          u.ExpiresAt,
		MustChangePassword: &mustChange,
		TotpEnabled:        totpEnabled,
		CreatedAt:          u.CreatedAt,
		UpdatedAt:          u.UpdatedAt,
	}
}

func toAuthSessionDTO(s access.Session, current bool) generated.AuthSession {
	return generated.AuthSession{
		Id:         s.ID.String(),
		UserAgent:  s.UserAgent,
		IpAddr:     s.IPAddr,
		Current:    current,
		LastSeenAt: s.LastSeenAt,
		ExpiresAt:  s.ExpiresAt,
		CreatedAt:  s.CreatedAt,
	}
}

func toWorkspaceDTO(ws access.Workspace) generated.Workspace {
	return generated.Workspace{
		Id:        ws.ID.String(),
		Slug:      ws.Slug,
		Name:      ws.Name,
		Kind:      generated.WorkspaceKind(ws.Kind),
		Role:      generated.WorkspaceRole(ws.Role),
		CreatedAt: ws.CreatedAt,
		UpdatedAt: ws.UpdatedAt,
	}
}

func derefString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
