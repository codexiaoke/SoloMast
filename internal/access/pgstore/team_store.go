package pgstore

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"solomast/internal/access"
	"solomast/internal/access/pgstore/dbgen"
	"solomast/internal/platform/id"
)

func (s *txStore) ListUsers(ctx context.Context, now time.Time) ([]access.UserAdminSummary, error) {
	rows, err := s.q.ListUsers(ctx, now)
	if err != nil {
		return nil, err
	}
	out := make([]access.UserAdminSummary, len(rows))
	for i, r := range rows {
		out[i] = access.UserAdminSummary{
			User: access.User{
				ID:                 id.UserID(r.ID),
				Username:           r.Username,
				DisplayName:        r.DisplayName,
				Role:               access.UserRole(r.Role),
				IsActive:           r.IsActive,
				ExpiresAt:          r.ExpiresAt,
				MustChangePassword: r.MustChangePassword,
				CreatedAt:          r.CreatedAt,
				UpdatedAt:          r.UpdatedAt,
			},
			TOTPEnabled:        r.TotpEnabled,
			WorkspaceCount:     r.WorkspaceCount,
			ActiveSessionCount: r.ActiveSessionCount,
		}
	}
	return out, nil
}

func (s *txStore) UpdateUserAdmin(ctx context.Context, user access.User) (access.User, error) {
	row, err := s.q.UpdateUserAdmin(ctx, dbgen.UpdateUserAdminParams{
		ID:          user.ID.String(),
		DisplayName: user.DisplayName,
		Role:        string(user.Role),
		IsActive:    user.IsActive,
		ExpiresAt:   user.ExpiresAt,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return access.User{}, access.ErrNotFound
		}
		return access.User{}, err
	}
	return toUser(row), nil
}

func (s *txStore) ResetUserPassword(ctx context.Context, userID id.UserID, passwordHash string) (bool, error) {
	n, err := s.q.ResetUserPassword(ctx, dbgen.ResetUserPasswordParams{
		ID:           userID.String(),
		PasswordHash: passwordHash,
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *txStore) RevokeAllUserSessions(ctx context.Context, userID id.UserID, revokedAt time.Time) error {
	return s.q.RevokeAllUserSessions(ctx, dbgen.RevokeAllUserSessionsParams{
		UserID:    userID.String(),
		RevokedAt: &revokedAt,
	})
}

func (s *txStore) GetWorkspaceByID(ctx context.Context, workspaceID id.WorkspaceID) (access.Workspace, error) {
	row, err := s.q.GetWorkspaceByID(ctx, workspaceID.String())
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return access.Workspace{}, access.ErrNotFound
		}
		return access.Workspace{}, err
	}
	return access.Workspace{
		ID:        id.WorkspaceID(row.ID),
		Slug:      row.Slug,
		Name:      row.Name,
		Kind:      access.WorkspaceKind(row.Kind),
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}, nil
}

func (s *txStore) UpdateWorkspaceName(ctx context.Context, workspaceID id.WorkspaceID, name string) (access.Workspace, error) {
	row, err := s.q.UpdateWorkspaceName(ctx, dbgen.UpdateWorkspaceNameParams{
		ID:   workspaceID.String(),
		Name: name,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return access.Workspace{}, access.ErrNotFound
		}
		return access.Workspace{}, err
	}
	return access.Workspace{
		ID:        id.WorkspaceID(row.ID),
		Slug:      row.Slug,
		Name:      row.Name,
		Kind:      access.WorkspaceKind(row.Kind),
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}, nil
}

func (s *txStore) ConvertWorkspaceToTeam(ctx context.Context, workspaceID id.WorkspaceID, name string) (access.Workspace, error) {
	row, err := s.q.ConvertWorkspaceToTeam(ctx, dbgen.ConvertWorkspaceToTeamParams{
		ID:   workspaceID.String(),
		Name: name,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return access.Workspace{}, access.ErrNotFound
		}
		return access.Workspace{}, err
	}
	return access.Workspace{
		ID:        id.WorkspaceID(row.ID),
		Slug:      row.Slug,
		Name:      row.Name,
		Kind:      access.WorkspaceKind(row.Kind),
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}, nil
}

func (s *txStore) DeleteWorkspace(ctx context.Context, workspaceID id.WorkspaceID) (bool, error) {
	n, err := s.q.DeleteWorkspace(ctx, workspaceID.String())
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *txStore) ListWorkspaceMembers(ctx context.Context, workspaceID id.WorkspaceID) ([]access.WorkspaceMemberDetail, error) {
	rows, err := s.q.ListWorkspaceMembers(ctx, workspaceID.String())
	if err != nil {
		return nil, err
	}
	out := make([]access.WorkspaceMemberDetail, len(rows))
	for i, r := range rows {
		out[i] = access.WorkspaceMemberDetail{
			WorkspaceID:        id.WorkspaceID(r.WorkspaceID),
			UserID:             id.UserID(r.UserID),
			Username:           r.Username,
			DisplayName:        r.DisplayName,
			AccountRole:        access.UserRole(r.AccountRole),
			WorkspaceRole:      access.WorkspaceRole(r.WorkspaceRole),
			IsActive:           r.IsActive,
			ExpiresAt:          r.ExpiresAt,
			MustChangePassword: r.MustChangePassword,
			GroupIDs:           []string{},
			JoinedAt:           r.JoinedAt,
		}
	}
	return out, nil
}

func (s *txStore) UpdateWorkspaceMemberRole(ctx context.Context, workspaceID id.WorkspaceID, userID id.UserID, role access.WorkspaceRole) (access.WorkspaceMember, error) {
	row, err := s.q.UpdateWorkspaceMemberRole(ctx, dbgen.UpdateWorkspaceMemberRoleParams{
		WorkspaceID: workspaceID.String(),
		UserID:      userID.String(),
		Role:        string(role),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return access.WorkspaceMember{}, access.ErrNotFound
		}
		return access.WorkspaceMember{}, err
	}
	return access.WorkspaceMember{
		WorkspaceID: id.WorkspaceID(row.WorkspaceID),
		UserID:      id.UserID(row.UserID),
		Role:        access.WorkspaceRole(row.Role),
		CreatedAt:   row.CreatedAt,
	}, nil
}

func (s *txStore) DeleteWorkspaceMember(ctx context.Context, workspaceID id.WorkspaceID, userID id.UserID) (bool, error) {
	n, err := s.q.DeleteWorkspaceMember(ctx, dbgen.DeleteWorkspaceMemberParams{
		WorkspaceID: workspaceID.String(),
		UserID:      userID.String(),
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *txStore) DeleteUserGroupMembershipsInWorkspace(ctx context.Context, workspaceID id.WorkspaceID, userID id.UserID) (int64, error) {
	return s.q.DeleteUserGroupMembershipsInWorkspace(ctx, dbgen.DeleteUserGroupMembershipsInWorkspaceParams{
		WorkspaceID: workspaceID.String(),
		UserID:      userID.String(),
	})
}

func (s *txStore) DeleteUserProjectAssignmentsInWorkspace(ctx context.Context, workspaceID id.WorkspaceID, userID id.UserID) (int64, error) {
	return s.q.DeleteUserProjectAssignmentsInWorkspace(ctx, dbgen.DeleteUserProjectAssignmentsInWorkspaceParams{
		WorkspaceID: workspaceID.String(),
		SubjectID:   userID.String(),
	})
}

func (s *txStore) DeleteUserProjectOverridesInWorkspace(ctx context.Context, workspaceID id.WorkspaceID, userID id.UserID) (int64, error) {
	return s.q.DeleteUserProjectOverridesInWorkspace(ctx, dbgen.DeleteUserProjectOverridesInWorkspaceParams{
		WorkspaceID: workspaceID.String(),
		UserID:      userID.String(),
	})
}

func (s *txStore) CreateWorkspaceInvitation(ctx context.Context, inv access.WorkspaceInvitation) (access.WorkspaceInvitation, error) {
	row, err := s.q.CreateWorkspaceInvitation(ctx, dbgen.CreateWorkspaceInvitationParams{
		ID:               inv.ID,
		WorkspaceID:      inv.WorkspaceID.String(),
		TokenHash:        inv.TokenHash,
		Role:             string(inv.Role),
		AccountRole:      string(inv.AccountRole),
		TargetUsername:   inv.TargetUsername,
		Note:             inv.Note,
		ExpiresAt:        inv.ExpiresAt,
		AccountExpiresAt: inv.AccountExpiresAt,
		CreatedBy:        inv.CreatedBy.String(),
	})
	if err != nil {
		return access.WorkspaceInvitation{}, err
	}
	return access.WorkspaceInvitation{
		ID:               row.ID,
		WorkspaceID:      id.WorkspaceID(row.WorkspaceID),
		WorkspaceName:    inv.WorkspaceName,
		TokenHash:        row.TokenHash,
		Role:             access.WorkspaceRole(row.Role),
		AccountRole:      access.UserRole(row.AccountRole),
		TargetUsername:   row.TargetUsername,
		Note:             row.Note,
		ExpiresAt:        row.ExpiresAt,
		AccountExpiresAt: row.AccountExpiresAt,
		CreatedBy:        id.UserID(row.CreatedBy),
		CreatedByName:    inv.CreatedByName,
		AcceptedAt:       row.AcceptedAt,
		RevokedAt:        row.RevokedAt,
		CreatedAt:        row.CreatedAt,
	}, nil
}

func (s *txStore) ListWorkspaceInvitations(ctx context.Context, workspaceID id.WorkspaceID) ([]access.WorkspaceInvitation, error) {
	rows, err := s.q.ListWorkspaceInvitations(ctx, workspaceID.String())
	if err != nil {
		return nil, err
	}
	out := make([]access.WorkspaceInvitation, len(rows))
	for i, r := range rows {
		var acceptedBy id.UserID
		if r.AcceptedBy != nil {
			acceptedBy = id.UserID(*r.AcceptedBy)
		}
		out[i] = access.WorkspaceInvitation{
			ID:               r.ID,
			WorkspaceID:      id.WorkspaceID(r.WorkspaceID),
			WorkspaceName:    r.WorkspaceName,
			TokenHash:        r.TokenHash,
			Role:             access.WorkspaceRole(r.Role),
			AccountRole:      access.UserRole(r.AccountRole),
			TargetUsername:   r.TargetUsername,
			Note:             r.Note,
			ExpiresAt:        r.ExpiresAt,
			AccountExpiresAt: r.AccountExpiresAt,
			CreatedBy:        id.UserID(r.CreatedBy),
			CreatedByName:    r.CreatedByName,
			AcceptedBy:       acceptedBy,
			AcceptedAt:       r.AcceptedAt,
			RevokedAt:        r.RevokedAt,
			CreatedAt:        r.CreatedAt,
		}
	}
	return out, nil
}

func (s *txStore) GetWorkspaceInvitationByTokenHash(ctx context.Context, tokenHash string) (access.WorkspaceInvitation, error) {
	r, err := s.q.GetWorkspaceInvitationByTokenHash(ctx, tokenHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return access.WorkspaceInvitation{}, access.ErrNotFound
		}
		return access.WorkspaceInvitation{}, err
	}
	var acceptedBy id.UserID
	if r.AcceptedBy != nil {
		acceptedBy = id.UserID(*r.AcceptedBy)
	}
	return access.WorkspaceInvitation{
		ID:               r.ID,
		WorkspaceID:      id.WorkspaceID(r.WorkspaceID),
		WorkspaceName:    r.WorkspaceName,
		TokenHash:        r.TokenHash,
		Role:             access.WorkspaceRole(r.Role),
		AccountRole:      access.UserRole(r.AccountRole),
		TargetUsername:   r.TargetUsername,
		Note:             r.Note,
		ExpiresAt:        r.ExpiresAt,
		AccountExpiresAt: r.AccountExpiresAt,
		CreatedBy:        id.UserID(r.CreatedBy),
		CreatedByName:    r.CreatedByName,
		AcceptedBy:       acceptedBy,
		AcceptedAt:       r.AcceptedAt,
		RevokedAt:        r.RevokedAt,
		CreatedAt:        r.CreatedAt,
	}, nil
}

func (s *txStore) AcceptWorkspaceInvitation(ctx context.Context, invID string, userID id.UserID, acceptedAt time.Time) (bool, error) {
	uStr := userID.String()
	n, err := s.q.AcceptWorkspaceInvitation(ctx, dbgen.AcceptWorkspaceInvitationParams{
		ID:         invID,
		AcceptedBy: &uStr,
		AcceptedAt: &acceptedAt,
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *txStore) RevokeWorkspaceInvitation(ctx context.Context, workspaceID id.WorkspaceID, invID string, revokedAt time.Time) (bool, error) {
	n, err := s.q.RevokeWorkspaceInvitation(ctx, dbgen.RevokeWorkspaceInvitationParams{
		WorkspaceID: workspaceID.String(),
		ID:          invID,
		RevokedAt:   &revokedAt,
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *txStore) CreateMemberGroup(ctx context.Context, grp access.MemberGroup) (access.MemberGroup, error) {
	row, err := s.q.CreateMemberGroup(ctx, dbgen.CreateMemberGroupParams{
		ID:          grp.ID,
		WorkspaceID: grp.WorkspaceID.String(),
		Name:        grp.Name,
		Description: grp.Description,
		CreatedBy:   grp.CreatedBy.String(),
	})
	if err != nil {
		if isUniqueViolation(err) {
			return access.MemberGroup{}, access.ErrAlreadyExists
		}
		return access.MemberGroup{}, err
	}
	return access.MemberGroup{
		ID:            row.ID,
		WorkspaceID:   id.WorkspaceID(row.WorkspaceID),
		Name:          row.Name,
		Description:   row.Description,
		CreatedBy:     id.UserID(row.CreatedBy),
		MemberUserIDs: []id.UserID{},
		CreatedAt:     row.CreatedAt,
		UpdatedAt:     row.UpdatedAt,
	}, nil
}

func (s *txStore) GetMemberGroup(ctx context.Context, workspaceID id.WorkspaceID, groupID string) (access.MemberGroup, error) {
	row, err := s.q.GetMemberGroup(ctx, dbgen.GetMemberGroupParams{
		WorkspaceID: workspaceID.String(),
		ID:          groupID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return access.MemberGroup{}, access.ErrNotFound
		}
		return access.MemberGroup{}, err
	}
	return access.MemberGroup{
		ID:                   row.ID,
		WorkspaceID:          id.WorkspaceID(row.WorkspaceID),
		Name:                 row.Name,
		Description:          row.Description,
		CreatedBy:            id.UserID(row.CreatedBy),
		MemberUserIDs:        []id.UserID{},
		AssignedProjectCount: row.AssignedProjectCount,
		CreatedAt:            row.CreatedAt,
		UpdatedAt:            row.UpdatedAt,
	}, nil
}

func (s *txStore) ListMemberGroups(ctx context.Context, workspaceID id.WorkspaceID) ([]access.MemberGroup, error) {
	rows, err := s.q.ListMemberGroups(ctx, workspaceID.String())
	if err != nil {
		return nil, err
	}
	out := make([]access.MemberGroup, len(rows))
	for i, r := range rows {
		out[i] = access.MemberGroup{
			ID:                   r.ID,
			WorkspaceID:          id.WorkspaceID(r.WorkspaceID),
			Name:                 r.Name,
			Description:          r.Description,
			CreatedBy:            id.UserID(r.CreatedBy),
			MemberUserIDs:        []id.UserID{},
			AssignedProjectCount: r.AssignedProjectCount,
			CreatedAt:            r.CreatedAt,
			UpdatedAt:            r.UpdatedAt,
		}
	}
	return out, nil
}

func (s *txStore) UpdateMemberGroup(ctx context.Context, grp access.MemberGroup) (access.MemberGroup, error) {
	row, err := s.q.UpdateMemberGroup(ctx, dbgen.UpdateMemberGroupParams{
		WorkspaceID: grp.WorkspaceID.String(),
		ID:          grp.ID,
		Name:        grp.Name,
		Description: grp.Description,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return access.MemberGroup{}, access.ErrNotFound
		}
		if isUniqueViolation(err) {
			return access.MemberGroup{}, access.ErrAlreadyExists
		}
		return access.MemberGroup{}, err
	}
	return access.MemberGroup{
		ID:            row.ID,
		WorkspaceID:   id.WorkspaceID(row.WorkspaceID),
		Name:          row.Name,
		Description:   row.Description,
		CreatedBy:     id.UserID(row.CreatedBy),
		MemberUserIDs: []id.UserID{},
		CreatedAt:     row.CreatedAt,
		UpdatedAt:     row.UpdatedAt,
	}, nil
}

func (s *txStore) DeleteMemberGroup(ctx context.Context, workspaceID id.WorkspaceID, groupID string) (bool, error) {
	n, err := s.q.DeleteMemberGroup(ctx, dbgen.DeleteMemberGroupParams{
		WorkspaceID: workspaceID.String(),
		ID:          groupID,
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *txStore) ListWorkspaceGroupMemberships(ctx context.Context, workspaceID id.WorkspaceID) (map[string][]id.UserID, error) {
	rows, err := s.q.ListWorkspaceGroupMemberships(ctx, workspaceID.String())
	if err != nil {
		return nil, err
	}
	out := make(map[string][]id.UserID)
	for _, r := range rows {
		out[r.GroupID] = append(out[r.GroupID], id.UserID(r.UserID))
	}
	return out, nil
}

func (s *txStore) ListUserGroupIDs(ctx context.Context, workspaceID id.WorkspaceID, userID id.UserID) ([]string, error) {
	return s.q.ListUserGroupIDs(ctx, dbgen.ListUserGroupIDsParams{
		WorkspaceID: workspaceID.String(),
		UserID:      userID.String(),
	})
}

func (s *txStore) ClearMemberGroupMembers(ctx context.Context, workspaceID id.WorkspaceID, groupID string) error {
	return s.q.ClearMemberGroupMembers(ctx, dbgen.ClearMemberGroupMembersParams{
		WorkspaceID: workspaceID.String(),
		GroupID:     groupID,
	})
}

func (s *txStore) InsertMemberGroupMember(ctx context.Context, workspaceID id.WorkspaceID, groupID string, userID, addedBy id.UserID) error {
	return s.q.InsertMemberGroupMember(ctx, dbgen.InsertMemberGroupMemberParams{
		WorkspaceID: workspaceID.String(),
		GroupID:     groupID,
		UserID:      userID.String(),
		AddedBy:     addedBy.String(),
	})
}

func (s *txStore) DeleteProjectAssignmentsForGroup(ctx context.Context, workspaceID id.WorkspaceID, groupID string) error {
	return s.q.DeleteProjectAssignmentsForGroup(ctx, dbgen.DeleteProjectAssignmentsForGroupParams{
		WorkspaceID: workspaceID.String(),
		SubjectID:   groupID,
	})
}

func (s *txStore) CreateProjectRoleAssignment(ctx context.Context, a access.ProjectRoleAssignment) (access.ProjectRoleAssignment, error) {
	row, err := s.q.CreateProjectRoleAssignment(ctx, dbgen.CreateProjectRoleAssignmentParams{
		ID:          a.ID,
		WorkspaceID: a.WorkspaceID.String(),
		ProjectID:   a.ProjectID.String(),
		SubjectType: string(a.SubjectType),
		SubjectID:   a.SubjectID,
		Role:        string(a.Role),
		ExpiresAt:   a.ExpiresAt,
		GrantedBy:   a.GrantedBy.String(),
	})
	if err != nil {
		if isUniqueViolation(err) {
			return access.ProjectRoleAssignment{}, access.ErrAlreadyExists
		}
		if isForeignKeyViolation(err) {
			return access.ProjectRoleAssignment{}, access.ErrNotFound
		}
		return access.ProjectRoleAssignment{}, err
	}
	return access.ProjectRoleAssignment{
		ID:          row.ID,
		WorkspaceID: id.WorkspaceID(row.WorkspaceID),
		ProjectID:   id.ProjectID(row.ProjectID),
		SubjectType: access.ProjectSubjectType(row.SubjectType),
		SubjectID:   row.SubjectID,
		Role:        access.ProjectRole(row.Role),
		ExpiresAt:   row.ExpiresAt,
		GrantedBy:   id.UserID(row.GrantedBy),
		CreatedAt:   row.CreatedAt,
	}, nil
}

func (s *txStore) ListProjectRoleAssignments(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID) ([]access.ProjectRoleAssignment, error) {
	rows, err := s.q.ListProjectRoleAssignments(ctx, dbgen.ListProjectRoleAssignmentsParams{
		WorkspaceID: workspaceID.String(),
		ProjectID:   projectID.String(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]access.ProjectRoleAssignment, len(rows))
	for i, r := range rows {
		out[i] = access.ProjectRoleAssignment{
			ID:           r.ID,
			WorkspaceID:  id.WorkspaceID(r.WorkspaceID),
			ProjectID:    id.ProjectID(r.ProjectID),
			SubjectType:  access.ProjectSubjectType(r.SubjectType),
			SubjectID:    r.SubjectID,
			SubjectLabel: r.SubjectLabel,
			Role:         access.ProjectRole(r.Role),
			ExpiresAt:    r.ExpiresAt,
			GrantedBy:    id.UserID(r.GrantedBy),
			CreatedAt:    r.CreatedAt,
		}
	}
	return out, nil
}

func (s *txStore) DeleteProjectRoleAssignment(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, assignmentID string) (bool, error) {
	n, err := s.q.DeleteProjectRoleAssignment(ctx, dbgen.DeleteProjectRoleAssignmentParams{
		WorkspaceID: workspaceID.String(),
		ProjectID:   projectID.String(),
		ID:          assignmentID,
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *txStore) UpsertProjectPermissionOverride(ctx context.Context, o access.ProjectPermissionOverride) (access.ProjectPermissionOverride, error) {
	row, err := s.q.UpsertProjectPermissionOverride(ctx, dbgen.UpsertProjectPermissionOverrideParams{
		ID:          o.ID,
		WorkspaceID: o.WorkspaceID.String(),
		ProjectID:   o.ProjectID.String(),
		UserID:      o.UserID.String(),
		Permission:  string(o.Permission),
		Effect:      string(o.Effect),
		Reason:      o.Reason,
		ExpiresAt:   o.ExpiresAt,
		GrantedBy:   o.GrantedBy.String(),
	})
	if err != nil {
		if isForeignKeyViolation(err) {
			return access.ProjectPermissionOverride{}, access.ErrNotFound
		}
		return access.ProjectPermissionOverride{}, err
	}
	return access.ProjectPermissionOverride{
		ID:          row.ID,
		WorkspaceID: id.WorkspaceID(row.WorkspaceID),
		ProjectID:   id.ProjectID(row.ProjectID),
		UserID:      id.UserID(row.UserID),
		Permission:  access.ProjectPermission(row.Permission),
		Effect:      access.PermissionEffect(row.Effect),
		Reason:      row.Reason,
		ExpiresAt:   row.ExpiresAt,
		GrantedBy:   id.UserID(row.GrantedBy),
		CreatedAt:   row.CreatedAt,
	}, nil
}

func (s *txStore) ListProjectPermissionOverrides(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID) ([]access.ProjectPermissionOverride, error) {
	rows, err := s.q.ListProjectPermissionOverrides(ctx, dbgen.ListProjectPermissionOverridesParams{
		WorkspaceID: workspaceID.String(),
		ProjectID:   projectID.String(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]access.ProjectPermissionOverride, len(rows))
	for i, r := range rows {
		out[i] = access.ProjectPermissionOverride{
			ID:          r.ID,
			WorkspaceID: id.WorkspaceID(r.WorkspaceID),
			ProjectID:   id.ProjectID(r.ProjectID),
			UserID:      id.UserID(r.UserID),
			Username:    r.Username,
			DisplayName: r.DisplayName,
			Permission:  access.ProjectPermission(r.Permission),
			Effect:      access.PermissionEffect(r.Effect),
			Reason:      r.Reason,
			ExpiresAt:   r.ExpiresAt,
			GrantedBy:   id.UserID(r.GrantedBy),
			CreatedAt:   r.CreatedAt,
		}
	}
	return out, nil
}

func (s *txStore) DeleteProjectPermissionOverride(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, overrideID string) (bool, error) {
	n, err := s.q.DeleteProjectPermissionOverride(ctx, dbgen.DeleteProjectPermissionOverrideParams{
		WorkspaceID: workspaceID.String(),
		ProjectID:   projectID.String(),
		ID:          overrideID,
	})
	if err != nil {
		return false, err
	}
	return n > 0, nil
}
