package httpapi

import (
	"context"
	"time"

	"solomast/internal/access"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// ListAdminUsers lists all local panel user accounts for super administrators.
func (h *apiHandler) ListAdminUsers(
	ctx context.Context,
	_ generated.ListAdminUsersRequestObject,
) (generated.ListAdminUsersResponseObject, error) {
	svc, err := h.requireAccessService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	users, err := svc.ListUsers(ctx, actor)
	if err != nil {
		return nil, err
	}
	items := make([]generated.AdminUserItem, len(users))
	for i, u := range users {
		items[i] = generated.AdminUserItem{
			Id:                 u.ID.String(),
			Username:           u.Username,
			DisplayName:        u.DisplayName,
			Role:               generated.UserRole(u.Role),
			IsActive:           u.IsActive,
			ExpiresAt:          u.ExpiresAt,
			MustChangePassword: u.MustChangePassword,
			TotpEnabled:        u.TOTPEnabled,
			WorkspaceCount:     int(u.WorkspaceCount),
			ActiveSessionCount: int(u.ActiveSessionCount),
			CreatedAt:          u.CreatedAt,
			UpdatedAt:          u.UpdatedAt,
		}
	}
	return generated.ListAdminUsers200JSONResponse{Items: items}, nil
}

// CreateAdminUser creates a new member or temporary account (super admin only).
func (h *apiHandler) CreateAdminUser(
	ctx context.Context,
	request generated.CreateAdminUserRequestObject,
) (generated.CreateAdminUserResponseObject, error) {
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
	var role access.UserRole
	if request.Body.Role != nil {
		role = access.UserRole(*request.Body.Role)
	}
	var wsID id.WorkspaceID
	if request.Body.WorkspaceId != nil && *request.Body.WorkspaceId != "" {
		wsID, err = id.ParseWorkspace(*request.Body.WorkspaceId)
		if err != nil {
			return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
		}
	}
	var wsRole access.WorkspaceRole
	if request.Body.WorkspaceRole != nil {
		wsRole = access.WorkspaceRole(*request.Body.WorkspaceRole)
	}

	created, err := svc.CreateUser(ctx, actor, access.CreateUserInput{
		Username:      request.Body.Username,
		DisplayName:   derefString(request.Body.DisplayName),
		Password:      request.Body.Password,
		Role:          role,
		ExpiresAt:     request.Body.ExpiresAt,
		WorkspaceID:   wsID,
		WorkspaceRole: wsRole,
		Meta:          requestMetaFromContext(ctx),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateAdminUser201JSONResponse(toAuthUserDTO(created, false)), nil
}

// UpdateAdminUser updates account display name, role, active state, or expiration.
func (h *apiHandler) UpdateAdminUser(
	ctx context.Context,
	request generated.UpdateAdminUserRequestObject,
) (generated.UpdateAdminUserResponseObject, error) {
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
	targetID, err := id.ParseUser(request.UserId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_USER_ID", "Invalid user ID.")
	}
	var rolePtr *access.UserRole
	if request.Body.Role != nil {
		r := access.UserRole(*request.Body.Role)
		rolePtr = &r
	}
	updated, err := svc.UpdateUser(ctx, actor, access.UpdateUserInput{
		TargetUserID: targetID,
		DisplayName:  request.Body.DisplayName,
		Role:         rolePtr,
		IsActive:     request.Body.IsActive,
		ExpiresAt:    request.Body.ExpiresAt,
		ClearExpiry:  request.Body.ClearExpiry != nil && *request.Body.ClearExpiry,
		Meta:         requestMetaFromContext(ctx),
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateAdminUser200JSONResponse(toAuthUserDTO(updated, false)), nil
}

// ResetAdminUserPassword resets a user's password and revokes all active sessions.
func (h *apiHandler) ResetAdminUserPassword(
	ctx context.Context,
	request generated.ResetAdminUserPasswordRequestObject,
) (generated.ResetAdminUserPasswordResponseObject, error) {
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
	targetID, err := id.ParseUser(request.UserId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_USER_ID", "Invalid user ID.")
	}
	if err := svc.ResetUserPassword(ctx, actor, access.ResetPasswordInput{
		TargetUserID: targetID,
		NewPassword:  request.Body.NewPassword,
		Meta:         requestMetaFromContext(ctx),
	}); err != nil {
		return nil, err
	}
	return generated.ResetAdminUserPassword204Response{}, nil
}

// CreateWorkspace creates a new collaborative team workspace.
func (h *apiHandler) CreateWorkspace(
	ctx context.Context,
	request generated.CreateWorkspaceRequestObject,
) (generated.CreateWorkspaceResponseObject, error) {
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
	ws, err := svc.CreateWorkspace(ctx, actor, access.CreateWorkspaceInput{
		Name: request.Body.Name,
		Slug: derefString(request.Body.Slug),
		Meta: requestMetaFromContext(ctx),
	})
	if err != nil {
		return nil, err
	}
	return generated.CreateWorkspace201JSONResponse(toWorkspaceDTO(ws)), nil
}

// UpdateWorkspace renames a workspace.
func (h *apiHandler) UpdateWorkspace(
	ctx context.Context,
	request generated.UpdateWorkspaceRequestObject,
) (generated.UpdateWorkspaceResponseObject, error) {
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
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	ws, err := svc.UpdateWorkspace(ctx, actor, access.UpdateWorkspaceInput{
		WorkspaceID: wsID,
		Name:        request.Body.Name,
		Meta:        requestMetaFromContext(ctx),
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateWorkspace200JSONResponse(toWorkspaceDTO(ws)), nil
}

// ConvertWorkspaceToTeam upgrades a personal workspace in place into a team workspace
// and provisions a fresh replacement personal workspace for the owner.
func (h *apiHandler) ConvertWorkspaceToTeam(
	ctx context.Context,
	request generated.ConvertWorkspaceToTeamRequestObject,
) (generated.ConvertWorkspaceToTeamResponseObject, error) {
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
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	var newName string
	if request.Body != nil && request.Body.Name != nil {
		newName = *request.Body.Name
	}
	res, err := svc.ConvertWorkspaceToTeam(ctx, actor, wsID, newName, requestMetaFromContext(ctx))
	if err != nil {
		return nil, err
	}
	return generated.ConvertWorkspaceToTeam200JSONResponse{
		Workspace:            toWorkspaceDTO(res.Workspace),
		NewPersonalWorkspace: toWorkspaceDTO(res.NewPersonalWorkspace),
	}, nil
}

// DeleteWorkspace dissolves a team workspace (owner only).
func (h *apiHandler) DeleteWorkspace(
	ctx context.Context,
	request generated.DeleteWorkspaceRequestObject,
) (generated.DeleteWorkspaceResponseObject, error) {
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
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	if err := svc.DeleteWorkspace(ctx, actor, wsID, requestMetaFromContext(ctx)); err != nil {
		return nil, err
	}
	return generated.DeleteWorkspace204Response{}, nil
}

// TransferWorkspaceOwnership transfers team workspace ownership to another active member.
func (h *apiHandler) TransferWorkspaceOwnership(
	ctx context.Context,
	request generated.TransferWorkspaceOwnershipRequestObject,
) (generated.TransferWorkspaceOwnershipResponseObject, error) {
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
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	targetID, err := id.ParseUser(request.Body.TargetUserId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_USER_ID", "Invalid target user ID.")
	}
	if err := svc.TransferWorkspaceOwnership(ctx, actor, wsID, targetID, requestMetaFromContext(ctx)); err != nil {
		return nil, err
	}
	return generated.TransferWorkspaceOwnership204Response{}, nil
}

// ListWorkspaceMembers lists members and their group memberships inside a workspace.
func (h *apiHandler) ListWorkspaceMembers(
	ctx context.Context,
	request generated.ListWorkspaceMembersRequestObject,
) (generated.ListWorkspaceMembersResponseObject, error) {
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
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	members, err := svc.ListWorkspaceMembers(ctx, actor, wsID)
	if err != nil {
		return nil, err
	}
	items := make([]generated.WorkspaceMemberItem, len(members))
	for i, m := range members {
		items[i] = toWorkspaceMemberDTO(m)
	}
	return generated.ListWorkspaceMembers200JSONResponse{Items: items}, nil
}

// AddWorkspaceMember adds an existing user into a team workspace.
func (h *apiHandler) AddWorkspaceMember(
	ctx context.Context,
	request generated.AddWorkspaceMemberRequestObject,
) (generated.AddWorkspaceMemberResponseObject, error) {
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
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	var targetID id.UserID
	if request.Body.UserId != nil && *request.Body.UserId != "" {
		targetID, err = id.ParseUser(*request.Body.UserId)
		if err != nil {
			return nil, apperr.InvalidArgument("INVALID_USER_ID", "Invalid user ID.")
		}
	}
	var role access.WorkspaceRole
	if request.Body.Role != nil {
		role = access.WorkspaceRole(*request.Body.Role)
	}
	added, err := svc.AddWorkspaceMember(ctx, actor, access.AddWorkspaceMemberInput{
		WorkspaceID: wsID,
		UserID:      targetID,
		Username:    derefString(request.Body.Username),
		Role:        role,
		Meta:        requestMetaFromContext(ctx),
	})
	if err != nil {
		return nil, err
	}
	return generated.AddWorkspaceMember201JSONResponse(toWorkspaceMemberDTO(added)), nil
}

// UpdateWorkspaceMemberRole changes a workspace member's role.
func (h *apiHandler) UpdateWorkspaceMemberRole(
	ctx context.Context,
	request generated.UpdateWorkspaceMemberRoleRequestObject,
) (generated.UpdateWorkspaceMemberRoleResponseObject, error) {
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
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	targetID, err := id.ParseUser(request.UserId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_USER_ID", "Invalid user ID.")
	}
	if _, err := svc.UpdateWorkspaceMemberRole(ctx, actor, wsID, targetID, access.WorkspaceRole(request.Body.Role), requestMetaFromContext(ctx)); err != nil {
		return nil, err
	}
	return generated.UpdateWorkspaceMemberRole204Response{}, nil
}

// RemoveWorkspaceMember removes a member from a team workspace and returns handover summary.
func (h *apiHandler) RemoveWorkspaceMember(
	ctx context.Context,
	request generated.RemoveWorkspaceMemberRequestObject,
) (generated.RemoveWorkspaceMemberResponseObject, error) {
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
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	targetID, err := id.ParseUser(request.UserId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_USER_ID", "Invalid user ID.")
	}
	handover, err := svc.RemoveWorkspaceMember(ctx, actor, wsID, targetID, requestMetaFromContext(ctx))
	if err != nil {
		return nil, err
	}
	return generated.RemoveWorkspaceMember200JSONResponse{
		RemovedUserId:          handover.RemovedUserID.String(),
		RemovedGroups:          int(handover.RemovedGroups),
		RemovedRoleAssignments: int(handover.RemovedRoleAssignments),
		RemovedOverrides:       int(handover.RemovedOverrides),
	}, nil
}

// ListWorkspaceInvitations lists invitations for a team workspace.
func (h *apiHandler) ListWorkspaceInvitations(
	ctx context.Context,
	request generated.ListWorkspaceInvitationsRequestObject,
) (generated.ListWorkspaceInvitationsResponseObject, error) {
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
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	invs, err := svc.ListWorkspaceInvitations(ctx, actor, wsID)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	items := make([]generated.WorkspaceInvitationItem, len(invs))
	for i, inv := range invs {
		items[i] = toWorkspaceInvitationDTO(inv, now)
	}
	return generated.ListWorkspaceInvitations200JSONResponse{Items: items}, nil
}

// CreateWorkspaceInvitation creates a single-use invite link for a team workspace.
func (h *apiHandler) CreateWorkspaceInvitation(
	ctx context.Context,
	request generated.CreateWorkspaceInvitationRequestObject,
) (generated.CreateWorkspaceInvitationResponseObject, error) {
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
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	in := access.CreateInvitationInput{
		WorkspaceID: wsID,
		Meta:        requestMetaFromContext(ctx),
	}
	if request.Body != nil {
		if request.Body.Role != nil {
			in.Role = access.WorkspaceRole(*request.Body.Role)
		}
		if request.Body.AccountRole != nil {
			in.AccountRole = access.UserRole(*request.Body.AccountRole)
		}
		in.TargetUsername = derefString(request.Body.TargetUsername)
		in.Note = derefString(request.Body.Note)
		in.ExpiresInHours = derefInt(request.Body.ExpiresInHours)
		in.AccountExpiresAt = request.Body.AccountExpiresAt
	}
	res, err := svc.CreateWorkspaceInvitation(ctx, actor, in)
	if err != nil {
		return nil, err
	}
	return generated.CreateWorkspaceInvitation201JSONResponse{
		Invitation: toWorkspaceInvitationDTO(res.Invitation, time.Now().UTC()),
		Token:      res.RawToken,
		InvitePath: "/invite/" + res.RawToken,
	}, nil
}

// RevokeWorkspaceInvitation revokes a pending invitation link.
func (h *apiHandler) RevokeWorkspaceInvitation(
	ctx context.Context,
	request generated.RevokeWorkspaceInvitationRequestObject,
) (generated.RevokeWorkspaceInvitationResponseObject, error) {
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
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	if err := svc.RevokeWorkspaceInvitation(ctx, actor, wsID, request.InvitationId, requestMetaFromContext(ctx)); err != nil {
		return nil, err
	}
	return generated.RevokeWorkspaceInvitation204Response{}, nil
}

// GetInvitationPreview returns safe public metadata for a workspace invitation link.
func (h *apiHandler) GetInvitationPreview(
	ctx context.Context,
	request generated.GetInvitationPreviewRequestObject,
) (generated.GetInvitationPreviewResponseObject, error) {
	svc, err := h.requireAccessService()
	if err != nil {
		return nil, err
	}
	preview, err := svc.GetInvitationPreview(ctx, request.Token)
	if err != nil {
		return nil, err
	}
	return generated.GetInvitationPreview200JSONResponse{
		Id:               preview.ID,
		WorkspaceId:      preview.WorkspaceID.String(),
		WorkspaceName:    preview.WorkspaceName,
		Role:             generated.WorkspaceRole(preview.Role),
		AccountRole:      generated.UserRole(preview.AccountRole),
		TargetUsername:   preview.TargetUsername,
		Note:             preview.Note,
		InvitedBy:        preview.InvitedBy,
		ExpiresAt:        preview.ExpiresAt,
		AccountExpiresAt: preview.AccountExpiresAt,
		Valid:            preview.Valid,
		Status:           preview.Status,
	}, nil
}

// AcceptWorkspaceInvitation joins a workspace either as the signed-in user or by creating a new account.
func (h *apiHandler) AcceptWorkspaceInvitation(
	ctx context.Context,
	request generated.AcceptWorkspaceInvitationRequestObject,
) (generated.AcceptWorkspaceInvitationResponseObject, error) {
	svc, err := h.requireAccessService()
	if err != nil {
		return nil, err
	}
	in := access.AcceptInvitationInput{
		RawToken: request.Token,
		Meta:     requestMetaFromContext(ctx),
	}
	if actor, ok := actorFromContext(ctx); ok {
		in.Actor = &actor
	}
	if request.Body != nil {
		in.Username = derefString(request.Body.Username)
		in.DisplayName = derefString(request.Body.DisplayName)
		in.Password = derefString(request.Body.Password)
	}
	res, err := svc.AcceptWorkspaceInvitation(ctx, in)
	if err != nil {
		return nil, err
	}
	if res.Session != nil && res.RawSessionToken != "" {
		setSessionCookie(ctx, res.RawSessionToken, res.Session.ExpiresAt)
	}
	return generated.AcceptWorkspaceInvitation200JSONResponse{
		Workspace:      toWorkspaceDTO(res.Workspace),
		User:           toAuthUserDTO(res.User, false),
		CreatedAccount: res.CreatedAccount,
	}, nil
}

// ListMemberGroups lists collaborator member groups inside a workspace.
func (h *apiHandler) ListMemberGroups(
	ctx context.Context,
	request generated.ListMemberGroupsRequestObject,
) (generated.ListMemberGroupsResponseObject, error) {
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
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	groups, err := svc.ListMemberGroups(ctx, actor, wsID)
	if err != nil {
		return nil, err
	}
	items := make([]generated.MemberGroupItem, len(groups))
	for i, g := range groups {
		items[i] = toMemberGroupDTO(g)
	}
	return generated.ListMemberGroups200JSONResponse{Items: items}, nil
}

// CreateMemberGroup creates a workspace member group.
func (h *apiHandler) CreateMemberGroup(
	ctx context.Context,
	request generated.CreateMemberGroupRequestObject,
) (generated.CreateMemberGroupResponseObject, error) {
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
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	grp, err := svc.CreateMemberGroup(ctx, actor, wsID, request.Body.Name, derefString(request.Body.Description), requestMetaFromContext(ctx))
	if err != nil {
		return nil, err
	}
	return generated.CreateMemberGroup201JSONResponse(toMemberGroupDTO(grp)), nil
}

// UpdateMemberGroup updates a member group's name and description.
func (h *apiHandler) UpdateMemberGroup(
	ctx context.Context,
	request generated.UpdateMemberGroupRequestObject,
) (generated.UpdateMemberGroupResponseObject, error) {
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
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	grp, err := svc.UpdateMemberGroup(ctx, actor, wsID, request.GroupId, request.Body.Name, derefString(request.Body.Description), requestMetaFromContext(ctx))
	if err != nil {
		return nil, err
	}
	return generated.UpdateMemberGroup200JSONResponse(toMemberGroupDTO(grp)), nil
}

// DeleteMemberGroup deletes a member group and revokes its project bindings.
func (h *apiHandler) DeleteMemberGroup(
	ctx context.Context,
	request generated.DeleteMemberGroupRequestObject,
) (generated.DeleteMemberGroupResponseObject, error) {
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
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	if err := svc.DeleteMemberGroup(ctx, actor, wsID, request.GroupId, requestMetaFromContext(ctx)); err != nil {
		return nil, err
	}
	return generated.DeleteMemberGroup204Response{}, nil
}

// SetMemberGroupMembers replaces all members of a member group.
func (h *apiHandler) SetMemberGroupMembers(
	ctx context.Context,
	request generated.SetMemberGroupMembersRequestObject,
) (generated.SetMemberGroupMembersResponseObject, error) {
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
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	userIDs := make([]id.UserID, 0, len(request.Body.UserIds))
	for _, raw := range request.Body.UserIds {
		uid, pErr := id.ParseUser(raw)
		if pErr != nil {
			return nil, apperr.InvalidArgument("INVALID_USER_ID", "Invalid member user ID.")
		}
		userIDs = append(userIDs, uid)
	}
	grp, err := svc.SetMemberGroupMembers(ctx, actor, wsID, request.GroupId, userIDs, requestMetaFromContext(ctx))
	if err != nil {
		return nil, err
	}
	return generated.SetMemberGroupMembers200JSONResponse(toMemberGroupDTO(grp)), nil
}

// GetProjectAccess returns project RBAC assignments, overrides, and catalog definitions.
func (h *apiHandler) GetProjectAccess(
	ctx context.Context,
	request generated.GetProjectAccessRequestObject,
) (generated.GetProjectAccessResponseObject, error) {
	svc, err := h.requireAccessService()
	if err != nil {
		return nil, err
	}
	projSvc, err := h.requireProjectsService()
	if err != nil {
		return nil, err
	}
	actor, ok := actorFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticated("UNAUTHENTICATED", "Authentication required.")
	}
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	prjID, err := id.ParseProject(request.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project ID.")
	}
	prj, err := projSvc.GetProject(ctx, actor.UserID, wsID, prjID)
	if err != nil {
		return nil, err
	}
	summary, err := svc.GetProjectAccess(ctx, actor, wsID, prjID, string(prj.Visibility))
	if err != nil {
		return nil, err
	}
	assignments := make([]generated.ProjectRoleAssignmentItem, len(summary.Assignments))
	for i, a := range summary.Assignments {
		assignments[i] = toProjectRoleAssignmentDTO(a)
	}
	overrides := make([]generated.ProjectPermissionOverrideItem, len(summary.Overrides))
	for i, o := range summary.Overrides {
		overrides[i] = toProjectPermissionOverrideDTO(o)
	}
	roles := make([]generated.RoleCatalogItem, len(summary.Roles))
	for i, r := range summary.Roles {
		perms := make([]string, len(r.Permissions))
		for j, p := range r.Permissions {
			perms[j] = string(p)
		}
		roles[i] = generated.RoleCatalogItem{
			Role:        generated.ProjectRole(r.Role),
			Label:       r.Label,
			Description: r.Description,
			Permissions: perms,
		}
	}
	perms := make([]generated.PermissionCatalogItem, len(summary.Permissions))
	for i, p := range summary.Permissions {
		perms[i] = generated.PermissionCatalogItem{
			Key:         string(p.Key),
			Label:       p.Label,
			Category:    p.Category,
			Sensitive:   p.Sensitive,
			Description: p.Description,
		}
	}
	return generated.GetProjectAccess200JSONResponse{
		ProjectId:   summary.ProjectID.String(),
		Visibility:  summary.Visibility,
		Assignments: assignments,
		Overrides:   overrides,
		Roles:       roles,
		Permissions: perms,
	}, nil
}

// CreateProjectRoleAssignment binds a user or member group to a built-in project role.
func (h *apiHandler) CreateProjectRoleAssignment(
	ctx context.Context,
	request generated.CreateProjectRoleAssignmentRequestObject,
) (generated.CreateProjectRoleAssignmentResponseObject, error) {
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
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	prjID, err := id.ParseProject(request.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project ID.")
	}
	created, err := svc.CreateProjectRoleAssignment(ctx, actor, access.ProjectRoleAssignment{
		WorkspaceID: wsID,
		ProjectID:   prjID,
		SubjectType: access.ProjectSubjectType(request.Body.SubjectType),
		SubjectID:   request.Body.SubjectId,
		Role:        access.ProjectRole(request.Body.Role),
		ExpiresAt:   request.Body.ExpiresAt,
	}, requestMetaFromContext(ctx))
	if err != nil {
		return nil, err
	}
	return generated.CreateProjectRoleAssignment201JSONResponse(toProjectRoleAssignmentDTO(created)), nil
}

// DeleteProjectRoleAssignment revokes a role assignment on a project.
func (h *apiHandler) DeleteProjectRoleAssignment(
	ctx context.Context,
	request generated.DeleteProjectRoleAssignmentRequestObject,
) (generated.DeleteProjectRoleAssignmentResponseObject, error) {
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
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	prjID, err := id.ParseProject(request.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project ID.")
	}
	if err := svc.DeleteProjectRoleAssignment(ctx, actor, wsID, prjID, request.AssignmentId, requestMetaFromContext(ctx)); err != nil {
		return nil, err
	}
	return generated.DeleteProjectRoleAssignment204Response{}, nil
}

// UpsertProjectPermissionOverride grants or explicitly restricts a permission for a member on a project.
func (h *apiHandler) UpsertProjectPermissionOverride(
	ctx context.Context,
	request generated.UpsertProjectPermissionOverrideRequestObject,
) (generated.UpsertProjectPermissionOverrideResponseObject, error) {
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
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	prjID, err := id.ParseProject(request.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project ID.")
	}
	uid, err := id.ParseUser(request.Body.UserId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_USER_ID", "Invalid user ID.")
	}
	saved, err := svc.UpsertProjectPermissionOverride(ctx, actor, access.ProjectPermissionOverride{
		WorkspaceID: wsID,
		ProjectID:   prjID,
		UserID:      uid,
		Permission:  access.ProjectPermission(request.Body.Permission),
		Effect:      access.PermissionEffect(request.Body.Effect),
		Reason:      derefString(request.Body.Reason),
		ExpiresAt:   request.Body.ExpiresAt,
	}, requestMetaFromContext(ctx))
	if err != nil {
		return nil, err
	}
	return generated.UpsertProjectPermissionOverride200JSONResponse(toProjectPermissionOverrideDTO(saved)), nil
}

// DeleteProjectPermissionOverride deletes a per-user permission override on a project.
func (h *apiHandler) DeleteProjectPermissionOverride(
	ctx context.Context,
	request generated.DeleteProjectPermissionOverrideRequestObject,
) (generated.DeleteProjectPermissionOverrideResponseObject, error) {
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
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	prjID, err := id.ParseProject(request.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project ID.")
	}
	if err := svc.DeleteProjectPermissionOverride(ctx, actor, wsID, prjID, request.OverrideId, requestMetaFromContext(ctx)); err != nil {
		return nil, err
	}
	return generated.DeleteProjectPermissionOverride204Response{}, nil
}

// PreviewProjectPermissions evaluates before-and-after effective permissions for a member.
func (h *apiHandler) PreviewProjectPermissions(
	ctx context.Context,
	request generated.PreviewProjectPermissionsRequestObject,
) (generated.PreviewProjectPermissionsResponseObject, error) {
	svc, err := h.requireAccessService()
	if err != nil {
		return nil, err
	}
	projSvc, err := h.requireProjectsService()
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
	wsID, err := id.ParseWorkspace(request.WorkspaceId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Invalid workspace ID.")
	}
	prjID, err := id.ParseProject(request.ProjectId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_PROJECT_ID", "Invalid project ID.")
	}
	targetUID, err := id.ParseUser(request.Body.TargetUserId)
	if err != nil {
		return nil, apperr.InvalidArgument("INVALID_USER_ID", "Invalid target user ID.")
	}
	prj, err := projSvc.GetProject(ctx, actor.UserID, wsID, prjID)
	if err != nil {
		return nil, err
	}

	previewIn := access.PermissionPreviewInput{
		WorkspaceID:       wsID,
		ProjectID:         prjID,
		TargetUserID:      targetUID,
		ProjectVisibility: string(prj.Visibility),
		ProjectCreatorID:  prj.CreatedBy,
		HypotheticalVis:   derefString(request.Body.HypotheticalVisibility),
	}
	if request.Body.RemoveAssignmentIds != nil {
		previewIn.RemoveAssignmentIDs = *request.Body.RemoveAssignmentIds
	}
	if request.Body.RemoveOverrideIds != nil {
		previewIn.RemoveOverrideIDs = *request.Body.RemoveOverrideIds
	}
	if request.Body.RemoveFromGroupIds != nil {
		previewIn.RemoveFromGroupIDs = *request.Body.RemoveFromGroupIds
	}
	if request.Body.AddToGroupIds != nil {
		previewIn.AddToGroupIDs = *request.Body.AddToGroupIds
	}
	if request.Body.AddAssignments != nil {
		for _, a := range *request.Body.AddAssignments {
			previewIn.AddAssignments = append(previewIn.AddAssignments, access.ProjectRoleAssignment{
				WorkspaceID: wsID,
				ProjectID:   prjID,
				SubjectType: access.ProjectSubjectType(a.SubjectType),
				SubjectID:   a.SubjectId,
				Role:        access.ProjectRole(a.Role),
				ExpiresAt:   a.ExpiresAt,
			})
		}
	}
	if request.Body.AddOverrides != nil {
		for _, o := range *request.Body.AddOverrides {
			uid, pErr := id.ParseUser(o.UserId)
			if pErr != nil {
				return nil, apperr.InvalidArgument("INVALID_USER_ID", "Invalid override user ID.")
			}
			previewIn.AddOverrides = append(previewIn.AddOverrides, access.ProjectPermissionOverride{
				WorkspaceID: wsID,
				ProjectID:   prjID,
				UserID:      uid,
				Permission:  access.ProjectPermission(o.Permission),
				Effect:      access.PermissionEffect(o.Effect),
				Reason:      derefString(o.Reason),
				ExpiresAt:   o.ExpiresAt,
			})
		}
	}

	res, err := svc.PreviewProjectPermissions(ctx, actor, previewIn)
	if err != nil {
		return nil, err
	}
	changes := make([]generated.PermissionPreviewChangeItem, len(res.Changes))
	for i, c := range res.Changes {
		changes[i] = generated.PermissionPreviewChangeItem{
			Permission: string(c.Permission),
			Label:      c.Label,
			Before:     c.Before,
			After:      c.After,
			Summary:    c.Summary,
		}
	}
	return generated.PreviewProjectPermissions200JSONResponse{
		TargetUserId:      res.TargetUserID.String(),
		TargetUsername:    res.TargetUsername,
		TargetDisplayName: res.TargetDisplay,
		WorkspaceRole:     generated.WorkspaceRole(res.WorkspaceRole),
		Before:            toPermissionEvalDTO(res.Before),
		After:             toPermissionEvalDTO(res.After),
		Changes:           changes,
	}, nil
}

func toWorkspaceMemberDTO(m access.WorkspaceMemberDetail) generated.WorkspaceMemberItem {
	groups := m.GroupIDs
	if groups == nil {
		groups = []string{}
	}
	return generated.WorkspaceMemberItem{
		UserId:             m.UserID.String(),
		Username:           m.Username,
		DisplayName:        m.DisplayName,
		AccountRole:        generated.UserRole(m.AccountRole),
		WorkspaceRole:      generated.WorkspaceRole(m.WorkspaceRole),
		IsActive:           m.IsActive,
		ExpiresAt:          m.ExpiresAt,
		MustChangePassword: m.MustChangePassword,
		GroupIds:           groups,
		JoinedAt:           m.JoinedAt,
	}
}

func toWorkspaceInvitationDTO(inv access.WorkspaceInvitation, now time.Time) generated.WorkspaceInvitationItem {
	status := "pending"
	switch {
	case inv.RevokedAt != nil:
		status = "revoked"
	case inv.AcceptedAt != nil:
		status = "accepted"
	case !inv.ExpiresAt.After(now):
		status = "expired"
	}
	return generated.WorkspaceInvitationItem{
		Id:               inv.ID,
		WorkspaceId:      inv.WorkspaceID.String(),
		Role:             generated.WorkspaceRole(inv.Role),
		AccountRole:      generated.UserRole(inv.AccountRole),
		TargetUsername:   inv.TargetUsername,
		Note:             inv.Note,
		Status:           status,
		ExpiresAt:        inv.ExpiresAt,
		AccountExpiresAt: inv.AccountExpiresAt,
		CreatedBy:        inv.CreatedBy.String(),
		CreatedByName:    inv.CreatedByName,
		AcceptedAt:       inv.AcceptedAt,
		RevokedAt:        inv.RevokedAt,
		CreatedAt:        inv.CreatedAt,
	}
}

func toMemberGroupDTO(g access.MemberGroup) generated.MemberGroupItem {
	uids := make([]string, len(g.MemberUserIDs))
	for i, uid := range g.MemberUserIDs {
		uids[i] = uid.String()
	}
	return generated.MemberGroupItem{
		Id:                   g.ID,
		WorkspaceId:          g.WorkspaceID.String(),
		Name:                 g.Name,
		Description:          g.Description,
		MemberUserIds:        uids,
		AssignedProjectCount: int(g.AssignedProjectCount),
		CreatedAt:            g.CreatedAt,
		UpdatedAt:            g.UpdatedAt,
	}
}

func toProjectRoleAssignmentDTO(a access.ProjectRoleAssignment) generated.ProjectRoleAssignmentItem {
	return generated.ProjectRoleAssignmentItem{
		Id:           a.ID,
		ProjectId:    a.ProjectID.String(),
		SubjectType:  generated.ProjectSubjectType(a.SubjectType),
		SubjectId:    a.SubjectID,
		SubjectLabel: a.SubjectLabel,
		Role:         generated.ProjectRole(a.Role),
		ExpiresAt:    a.ExpiresAt,
		GrantedBy:    a.GrantedBy.String(),
		CreatedAt:    a.CreatedAt,
	}
}

func toProjectPermissionOverrideDTO(o access.ProjectPermissionOverride) generated.ProjectPermissionOverrideItem {
	return generated.ProjectPermissionOverrideItem{
		Id:          o.ID,
		ProjectId:   o.ProjectID.String(),
		UserId:      o.UserID.String(),
		Username:    o.Username,
		DisplayName: o.DisplayName,
		Permission:  string(o.Permission),
		Effect:      generated.PermissionEffect(o.Effect),
		Reason:      o.Reason,
		ExpiresAt:   o.ExpiresAt,
		GrantedBy:   o.GrantedBy.String(),
		CreatedAt:   o.CreatedAt,
	}
}

func toPermissionEvalDTO(e access.ProjectPermissionEvaluation) generated.PermissionEvaluationItem {
	decisions := make([]generated.PermissionDecisionItem, len(e.Decisions))
	for i, d := range e.Decisions {
		srcs := make([]generated.PermissionSourceItem, len(d.Sources))
		for j, s := range d.Sources {
			var reason *string
			if s.Reason != "" {
				r := s.Reason
				reason = &r
			}
			srcs[j] = generated.PermissionSourceItem{
				Kind:      s.Kind,
				Label:     s.Label,
				Effect:    s.Effect,
				Reason:    reason,
				ExpiresAt: s.ExpiresAt,
			}
		}
		var deniedBy *string
		if d.DeniedBy != "" {
			db := d.DeniedBy
			deniedBy = &db
		}
		decisions[i] = generated.PermissionDecisionItem{
			Permission: string(d.Permission),
			Label:      d.Label,
			Category:   d.Category,
			Sensitive:  d.Sensitive,
			Allowed:    d.Allowed,
			DeniedBy:   deniedBy,
			ExpiresAt:  d.ExpiresAt,
			Sources:    srcs,
		}
	}
	return generated.PermissionEvaluationItem{
		CanView:          e.CanView,
		VisibilitySource: e.VisibilitySource,
		Decisions:        decisions,
	}
}
