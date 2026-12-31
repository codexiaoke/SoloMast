package access

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
)

const (
	invitationTokenBytes   = 24
	defaultInvitationHours = 72
	maxInvitationHours     = 24 * 30
	maxWorkspaceNameLen    = 100
	maxNoteLen             = 300
)

var workspaceSlugRe = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// CreateUserInput carries super-admin parameters to create a new local account.
type CreateUserInput struct {
	Username      string
	DisplayName   string
	Password      string
	Role          UserRole
	ExpiresAt     *time.Time
	WorkspaceID   id.WorkspaceID
	WorkspaceRole WorkspaceRole
	Meta          RequestMeta
}

// UpdateUserInput carries super-admin patches for an existing local account.
type UpdateUserInput struct {
	TargetUserID id.UserID
	DisplayName  *string
	Role         *UserRole
	IsActive     *bool
	ExpiresAt    *time.Time
	ClearExpiry  bool
	Meta         RequestMeta
}

// ResetPasswordInput carries super-admin parameters to reset a user's password.
type ResetPasswordInput struct {
	TargetUserID id.UserID
	NewPassword  string
	Meta         RequestMeta
}

// CreateWorkspaceInput holds parameters for creating a shared team workspace.
type CreateWorkspaceInput struct {
	Name string
	Slug string
	Meta RequestMeta
}

// UpdateWorkspaceInput renames a workspace.
type UpdateWorkspaceInput struct {
	WorkspaceID id.WorkspaceID
	Name        string
	Meta        RequestMeta
}

// AddWorkspaceMemberInput adds an existing user into a team workspace.
type AddWorkspaceMemberInput struct {
	WorkspaceID id.WorkspaceID
	UserID      id.UserID
	Username    string
	Role        WorkspaceRole
	Meta        RequestMeta
}

// CreateInvitationInput creates a single-use invitation link for a team workspace.
type CreateInvitationInput struct {
	WorkspaceID      id.WorkspaceID
	Role             WorkspaceRole
	AccountRole      UserRole
	TargetUsername   string
	Note             string
	ExpiresInHours   int
	AccountExpiresAt *time.Time
	Meta             RequestMeta
}

// CreateInvitationResult returns the persisted invitation and one-time raw token.
type CreateInvitationResult struct {
	Invitation WorkspaceInvitation
	RawToken   string
}

// AcceptInvitationInput accepts an invitation either as a signed-in user or by registering a new account.
type AcceptInvitationInput struct {
	RawToken    string
	Actor       *Actor
	Username    string
	DisplayName string
	Password    string
	Meta        RequestMeta
}

// AcceptInvitationResult returns the joined workspace and optional freshly issued session for new signups.
type AcceptInvitationResult struct {
	Workspace       Workspace
	User            User
	Session         *Session
	RawSessionToken string
	CreatedAccount  bool
}

// ListUsers returns all local accounts for super-admin management.
func (s *Service) ListUsers(ctx context.Context, actor Actor) ([]UserAdminSummary, error) {
	if actor.Role != RoleSuperAdmin {
		return nil, apperr.Forbidden("SUPER_ADMIN_REQUIRED", "Only super administrators can manage panel accounts.")
	}
	items, err := s.store.ListUsers(ctx, s.clock.Now().UTC())
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	return items, nil
}

// CreateUser provisions a new local member or temporary account, creates their personal
// workspace, and optionally adds them to a target team workspace in one transaction.
func (s *Service) CreateUser(ctx context.Context, actor Actor, in CreateUserInput) (User, error) {
	if actor.Role != RoleSuperAdmin {
		return User{}, apperr.Forbidden("SUPER_ADMIN_REQUIRED", "Only super administrators can create panel accounts.")
	}
	username := strings.TrimSpace(in.Username)
	if !usernamePattern.MatchString(username) {
		return User{}, apperr.InvalidArgument("INVALID_USERNAME", "Username must be 3-64 characters using letters, digits, '.', '_', or '-'.")
	}
	if len(in.Password) < minPasswordLen || len(in.Password) > maxPasswordLen {
		return User{}, apperr.InvalidArgument("INVALID_PASSWORD", "Password must be between 8 and 128 characters.")
	}
	displayName := strings.TrimSpace(in.DisplayName)
	if displayName == "" {
		displayName = username
	}
	if len(displayName) > 100 {
		return User{}, apperr.InvalidArgument("INVALID_DISPLAY_NAME", "Display name must be at most 100 characters.")
	}
	role := in.Role
	if role == "" {
		role = RoleMember
	}
	if !isValidUserRole(role) {
		return User{}, apperr.InvalidArgument("INVALID_ROLE", "Unsupported account role.")
	}

	now := s.clock.Now().UTC()
	var expiresAt *time.Time
	if in.ExpiresAt != nil {
		t := in.ExpiresAt.UTC()
		if !t.After(now) {
			return User{}, apperr.InvalidArgument("INVALID_EXPIRY", "Account expiration must be in the future.")
		}
		expiresAt = &t
	} else if role == RoleTemporary {
		return User{}, apperr.InvalidArgument("EXPIRY_REQUIRED", "Temporary accounts require an expiration time.")
	}

	wsRole := in.WorkspaceRole
	if !in.WorkspaceID.IsZero() {
		if wsRole == "" {
			wsRole = WorkspaceRoleMember
		}
		if wsRole != WorkspaceRoleAdmin && wsRole != WorkspaceRoleMember {
			return User{}, apperr.InvalidArgument("INVALID_WORKSPACE_ROLE", "Workspace role must be admin or member.")
		}
	}

	// Hash outside DB transaction to avoid holding locks during Argon2id work.
	passwordHash, err := crypto.HashPassword(in.Password)
	if err != nil {
		return User{}, fmt.Errorf("hash user password: %w", err)
	}

	userID := id.NewUser()
	personalWSID := id.NewWorkspace()
	personalSlugVal := "personal-" + shortSuffix(userID.String())

	var created User
	err = s.store.InTx(ctx, func(tx Tx) error {
		if !in.WorkspaceID.IsZero() {
			targetWS, txErr := tx.GetWorkspaceByID(ctx, in.WorkspaceID)
			if txErr != nil {
				if errors.Is(txErr, ErrNotFound) {
					return apperr.NotFound("WORKSPACE_NOT_FOUND", "Target workspace not found.")
				}
				return fmt.Errorf("load target workspace: %w", txErr)
			}
			if targetWS.Kind != WorkspaceKindTeam {
				return apperr.InvalidArgument("PERSONAL_WORKSPACE_SINGLE_USER", "Members can only be added to team workspaces.")
			}
		}

		var txErr error
		created, txErr = tx.CreateUser(ctx, User{
			ID:                 userID,
			Username:           username,
			DisplayName:        displayName,
			PasswordHash:       passwordHash,
			Role:               role,
			IsActive:           true,
			ExpiresAt:          expiresAt,
			MustChangePassword: true,
		})
		if txErr != nil {
			if errors.Is(txErr, ErrAlreadyExists) {
				return apperr.Conflict("USERNAME_TAKEN", "A user with this username already exists.")
			}
			return fmt.Errorf("create user: %w", txErr)
		}

		if _, txErr = tx.CreateWorkspace(ctx, Workspace{
			ID:   personalWSID,
			Slug: personalSlugVal,
			Name: displayName + " 的个人空间",
			Kind: WorkspaceKindPersonal,
		}); txErr != nil {
			return fmt.Errorf("create user personal workspace: %w", txErr)
		}
		if _, txErr = tx.InsertWorkspaceMember(ctx, WorkspaceMember{
			WorkspaceID: personalWSID,
			UserID:      created.ID,
			Role:        WorkspaceRoleOwner,
		}); txErr != nil {
			return fmt.Errorf("link user personal workspace: %w", txErr)
		}

		if !in.WorkspaceID.IsZero() {
			if _, txErr = tx.InsertWorkspaceMember(ctx, WorkspaceMember{
				WorkspaceID: in.WorkspaceID,
				UserID:      created.ID,
				Role:        wsRole,
			}); txErr != nil {
				return fmt.Errorf("add new user to team workspace: %w", txErr)
			}
		}

		return s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: in.WorkspaceID,
			ActorID:     actor.UserID,
			Action:      "admin.user.created",
			TargetType:  "user",
			TargetID:    created.ID.String(),
			Result:      AuditResultSuccess,
			IPAddr:      in.Meta.IPAddr,
			Details: map[string]any{
				"username":    created.Username,
				"role":        string(created.Role),
				"workspaceId": in.WorkspaceID.String(),
			},
		})
	})
	if err != nil {
		return User{}, err
	}
	return created, nil
}

// UpdateUser updates an account's display name, role, active state, or expiration.
// Disabling a user atomically revokes all active sessions.
func (s *Service) UpdateUser(ctx context.Context, actor Actor, in UpdateUserInput) (User, error) {
	if actor.Role != RoleSuperAdmin {
		return User{}, apperr.Forbidden("SUPER_ADMIN_REQUIRED", "Only super administrators can update panel accounts.")
	}
	if in.TargetUserID.IsZero() {
		return User{}, apperr.InvalidArgument("INVALID_USER_ID", "User ID is required.")
	}

	now := s.clock.Now().UTC()
	var updated User
	var wasDisabled bool

	err := s.store.InTx(ctx, func(tx Tx) error {
		cur, txErr := tx.GetUserByID(ctx, in.TargetUserID)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("USER_NOT_FOUND", "User account not found.")
			}
			return fmt.Errorf("load user: %w", txErr)
		}

		if in.DisplayName != nil {
			name := strings.TrimSpace(*in.DisplayName)
			if name == "" || len(name) > 100 {
				return apperr.InvalidArgument("INVALID_DISPLAY_NAME", "Display name must be 1-100 characters.")
			}
			cur.DisplayName = name
		}
		if in.Role != nil {
			if !isValidUserRole(*in.Role) {
				return apperr.InvalidArgument("INVALID_ROLE", "Unsupported account role.")
			}
			if cur.ID == actor.UserID && *in.Role != RoleSuperAdmin {
				return apperr.InvalidArgument("SELF_DEMOTE_FORBIDDEN", "You cannot demote your own super administrator account.")
			}
			cur.Role = *in.Role
		}
		if in.IsActive != nil {
			if cur.ID == actor.UserID && !*in.IsActive {
				return apperr.InvalidArgument("SELF_DISABLE_FORBIDDEN", "You cannot disable your own account.")
			}
			wasDisabled = cur.IsActive && !*in.IsActive
			cur.IsActive = *in.IsActive
		}
		if in.ClearExpiry {
			cur.ExpiresAt = nil
		} else if in.ExpiresAt != nil {
			t := in.ExpiresAt.UTC()
			if !t.After(now) {
				return apperr.InvalidArgument("INVALID_EXPIRY", "Expiration time must be in the future.")
			}
			cur.ExpiresAt = &t
		}
		if cur.Role == RoleTemporary && cur.ExpiresAt == nil {
			return apperr.InvalidArgument("EXPIRY_REQUIRED", "Temporary accounts require an expiration time.")
		}

		updated, txErr = tx.UpdateUserAdmin(ctx, cur)
		if txErr != nil {
			return fmt.Errorf("update user: %w", txErr)
		}
		if !updated.IsActive {
			if txErr = tx.RevokeAllUserSessions(ctx, updated.ID, now); txErr != nil {
				return fmt.Errorf("revoke disabled user sessions: %w", txErr)
			}
		}

		return s.recordAuditTx(ctx, tx, AuditEntry{
			ActorID:    actor.UserID,
			Action:     "admin.user.updated",
			TargetType: "user",
			TargetID:   updated.ID.String(),
			Result:     AuditResultSuccess,
			IPAddr:     in.Meta.IPAddr,
			Details: map[string]any{
				"username": updated.Username,
				"role":     string(updated.Role),
				"isActive": updated.IsActive,
			},
		})
	})
	if err != nil {
		return User{}, err
	}

	if wasDisabled {
		s.emitSecurityAlert(ctx, SecurityAlert{
			ActorID:   actor.UserID,
			EventType: "security.account_disabled",
			Severity:  "warn",
			Title:     fmt.Sprintf("已停用账号 %s 并撤销全部会话", updated.Username),
			Body:      fmt.Sprintf("操作人: %s · 来源 IP: %s。", actor.Username, fallbackIP(in.Meta.IPAddr)),
		})
	}
	return updated, nil
}

// ResetUserPassword sets a temporary password for a user and revokes all their active sessions.
func (s *Service) ResetUserPassword(ctx context.Context, actor Actor, in ResetPasswordInput) error {
	if actor.Role != RoleSuperAdmin {
		return apperr.Forbidden("SUPER_ADMIN_REQUIRED", "Only super administrators can reset user passwords.")
	}
	if in.TargetUserID.IsZero() {
		return apperr.InvalidArgument("INVALID_USER_ID", "User ID is required.")
	}
	if len(in.NewPassword) < minPasswordLen || len(in.NewPassword) > maxPasswordLen {
		return apperr.InvalidArgument("INVALID_PASSWORD", "Password must be between 8 and 128 characters.")
	}

	newHash, err := crypto.HashPassword(in.NewPassword)
	if err != nil {
		return fmt.Errorf("hash reset password: %w", err)
	}

	now := s.clock.Now().UTC()
	var targetUsername string
	err = s.store.InTx(ctx, func(tx Tx) error {
		u, txErr := tx.GetUserByID(ctx, in.TargetUserID)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("USER_NOT_FOUND", "User account not found.")
			}
			return fmt.Errorf("load user: %w", txErr)
		}
		targetUsername = u.Username
		if _, txErr = tx.ResetUserPassword(ctx, in.TargetUserID, newHash); txErr != nil {
			return fmt.Errorf("reset user password: %w", txErr)
		}
		if txErr = tx.RevokeAllUserSessions(ctx, in.TargetUserID, now); txErr != nil {
			return fmt.Errorf("revoke user sessions after reset: %w", txErr)
		}
		return s.recordAuditTx(ctx, tx, AuditEntry{
			ActorID:    actor.UserID,
			Action:     "admin.user.password_reset",
			TargetType: "user",
			TargetID:   in.TargetUserID.String(),
			Result:     AuditResultSuccess,
			IPAddr:     in.Meta.IPAddr,
			Details:    map[string]any{"username": targetUsername},
		})
	})
	if err != nil {
		return err
	}

	s.emitSecurityAlert(ctx, SecurityAlert{
		ActorID:   actor.UserID,
		EventType: "security.password_reset",
		Severity:  "warn",
		Title:     fmt.Sprintf("管理员已重置账号 %s 的密码", targetUsername),
		Body:      fmt.Sprintf("操作人: %s · 该账号所有历史登录会话已立即下线。", actor.Username),
	})
	return nil
}

// CreateWorkspace creates a new collaborative team workspace owned by actor.
func (s *Service) CreateWorkspace(ctx context.Context, actor Actor, in CreateWorkspaceInput) (Workspace, error) {
	if actor.Role == RoleTemporary {
		return Workspace{}, apperr.Forbidden("TEMPORARY_ACCOUNT_RESTRICTED", "Temporary accounts cannot create team workspaces.")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > maxWorkspaceNameLen {
		return Workspace{}, apperr.InvalidArgument("INVALID_WORKSPACE_NAME", "Workspace name must be 1-100 characters.")
	}
	wsID := id.NewWorkspace()
	slug := strings.ToLower(strings.TrimSpace(in.Slug))
	if slug == "" {
		slug = makeWorkspaceSlug(name, wsID)
	} else if len(slug) > 64 || !workspaceSlugRe.MatchString(slug) {
		return Workspace{}, apperr.InvalidArgument("INVALID_WORKSPACE_SLUG", "Workspace slug must use lowercase letters, digits, and hyphens.")
	}

	var created Workspace
	err := s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		created, txErr = tx.CreateWorkspace(ctx, Workspace{
			ID:   wsID,
			Slug: slug,
			Name: name,
			Kind: WorkspaceKindTeam,
		})
		if txErr != nil {
			if errors.Is(txErr, ErrAlreadyExists) {
				return apperr.Conflict("WORKSPACE_SLUG_TAKEN", "A workspace with this slug already exists.")
			}
			return fmt.Errorf("create team workspace: %w", txErr)
		}
		if _, txErr = tx.InsertWorkspaceMember(ctx, WorkspaceMember{
			WorkspaceID: created.ID,
			UserID:      actor.UserID,
			Role:        WorkspaceRoleOwner,
		}); txErr != nil {
			return fmt.Errorf("add workspace owner: %w", txErr)
		}
		created.Role = WorkspaceRoleOwner

		return s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: created.ID,
			ActorID:     actor.UserID,
			Action:      "workspace.created",
			TargetType:  "workspace",
			TargetID:    created.ID.String(),
			Result:      AuditResultSuccess,
			IPAddr:      in.Meta.IPAddr,
			Details:     map[string]any{"name": created.Name, "slug": created.Slug},
		})
	})
	if err != nil {
		return Workspace{}, err
	}
	return created, nil
}

// UpdateWorkspace renames a workspace when actor is an owner or admin.
func (s *Service) UpdateWorkspace(ctx context.Context, actor Actor, in UpdateWorkspaceInput) (Workspace, error) {
	if in.WorkspaceID.IsZero() {
		return Workspace{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > maxWorkspaceNameLen {
		return Workspace{}, apperr.InvalidArgument("INVALID_WORKSPACE_NAME", "Workspace name must be 1-100 characters.")
	}
	member, err := s.requireWorkspaceAdmin(ctx, actor.UserID, in.WorkspaceID)
	if err != nil {
		return Workspace{}, err
	}

	var updated Workspace
	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		updated, txErr = tx.UpdateWorkspaceName(ctx, in.WorkspaceID, name)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("WORKSPACE_NOT_FOUND", "Workspace not found.")
			}
			return fmt.Errorf("rename workspace: %w", txErr)
		}
		updated.Role = member.Role
		return s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: in.WorkspaceID,
			ActorID:     actor.UserID,
			Action:      "workspace.updated",
			TargetType:  "workspace",
			TargetID:    in.WorkspaceID.String(),
			Result:      AuditResultSuccess,
			IPAddr:      in.Meta.IPAddr,
			Details:     map[string]any{"name": name},
		})
	})
	if err != nil {
		return Workspace{}, err
	}
	return updated, nil
}

// TransferWorkspaceOwnership transfers ownership of a team workspace to another member.
func (s *Service) TransferWorkspaceOwnership(ctx context.Context, actor Actor, workspaceID id.WorkspaceID, targetUserID id.UserID, meta RequestMeta) error {
	if workspaceID.IsZero() || targetUserID.IsZero() {
		return apperr.InvalidArgument("INVALID_ID", "Workspace ID and target user ID are required.")
	}
	if actor.UserID == targetUserID {
		return apperr.InvalidArgument("ALREADY_OWNER", "Target user is already the workspace owner.")
	}

	var targetUsername string
	err := s.store.InTx(ctx, func(tx Tx) error {
		ws, txErr := tx.GetWorkspaceByID(ctx, workspaceID)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("WORKSPACE_NOT_FOUND", "Workspace not found.")
			}
			return fmt.Errorf("load workspace: %w", txErr)
		}
		if ws.Kind != WorkspaceKindTeam {
			return apperr.InvalidArgument("PERSONAL_WORKSPACE_FIXED_OWNER", "Personal workspace ownership cannot be transferred.")
		}
		callerMember, txErr := tx.GetWorkspaceMember(ctx, workspaceID, actor.UserID)
		if txErr != nil || callerMember.Role != WorkspaceRoleOwner {
			return apperr.Forbidden("WORKSPACE_OWNER_REQUIRED", "Only the workspace owner can transfer ownership.")
		}
		if _, txErr = tx.GetWorkspaceMember(ctx, workspaceID, targetUserID); txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("MEMBER_NOT_FOUND", "Target user is not a member of this workspace.")
			}
			return fmt.Errorf("load target member: %w", txErr)
		}
		targetUser, txErr := tx.GetUserByID(ctx, targetUserID)
		if txErr != nil {
			return fmt.Errorf("load target user: %w", txErr)
		}
		if !targetUser.IsActive || targetUser.Role == RoleTemporary {
			return apperr.InvalidArgument("INVALID_OWNER_TARGET", "Ownership can only be transferred to an active permanent member.")
		}
		targetUsername = targetUser.Username

		if _, txErr = tx.UpdateWorkspaceMemberRole(ctx, workspaceID, actor.UserID, WorkspaceRoleAdmin); txErr != nil {
			return fmt.Errorf("demote previous owner: %w", txErr)
		}
		if _, txErr = tx.UpdateWorkspaceMemberRole(ctx, workspaceID, targetUserID, WorkspaceRoleOwner); txErr != nil {
			return fmt.Errorf("promote new owner: %w", txErr)
		}
		return s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: workspaceID,
			ActorID:     actor.UserID,
			Action:      "workspace.ownership.transferred",
			TargetType:  "workspace",
			TargetID:    workspaceID.String(),
			Result:      AuditResultSuccess,
			IPAddr:      meta.IPAddr,
			Details:     map[string]any{"newOwnerId": targetUserID.String(), "newOwnerUsername": targetUsername},
		})
	})
	if err != nil {
		return err
	}

	s.emitSecurityAlert(ctx, SecurityAlert{
		WorkspaceID: workspaceID,
		ActorID:     actor.UserID,
		EventType:   "security.workspace_ownership_transferred",
		Severity:    "warn",
		Title:       fmt.Sprintf("团队空间所有权已转让给 %s", targetUsername),
		Body:        fmt.Sprintf("原所有者 %s 已变更为空间管理员。", actor.Username),
	})
	return nil
}

// ConvertWorkspaceToTeamResult returns the upgraded team workspace and the freshly
// provisioned replacement personal workspace for the owner.
type ConvertWorkspaceToTeamResult struct {
	Workspace            Workspace
	NewPersonalWorkspace Workspace
}

// ConvertWorkspaceToTeam upgrades an owner's personal workspace in place into a collaborative
// team workspace while keeping all existing projects private by default and provisioning a
// fresh blank personal workspace for the owner.
func (s *Service) ConvertWorkspaceToTeam(
	ctx context.Context,
	actor Actor,
	workspaceID id.WorkspaceID,
	newName string,
	meta RequestMeta,
) (ConvertWorkspaceToTeamResult, error) {
	if workspaceID.IsZero() {
		return ConvertWorkspaceToTeamResult{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if actor.Role == RoleTemporary {
		return ConvertWorkspaceToTeamResult{}, apperr.Forbidden("TEMPORARY_ACCOUNT_RESTRICTED", "Temporary accounts cannot convert workspaces to team mode.")
	}
	trimmedName := strings.TrimSpace(newName)
	if len(trimmedName) > maxWorkspaceNameLen {
		return ConvertWorkspaceToTeamResult{}, apperr.InvalidArgument("INVALID_WORKSPACE_NAME", "Workspace name must be at most 100 characters.")
	}

	var res ConvertWorkspaceToTeamResult
	err := s.store.InTx(ctx, func(tx Tx) error {
		ws, txErr := tx.GetWorkspaceByID(ctx, workspaceID)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("WORKSPACE_NOT_FOUND", "Workspace not found.")
			}
			return fmt.Errorf("load workspace: %w", txErr)
		}
		if ws.Kind != WorkspaceKindPersonal {
			return apperr.Conflict("ALREADY_TEAM_WORKSPACE", "This workspace is already a team workspace.")
		}
		caller, txErr := tx.GetWorkspaceMember(ctx, workspaceID, actor.UserID)
		if txErr != nil || caller.Role != WorkspaceRoleOwner {
			return apperr.Forbidden("WORKSPACE_OWNER_REQUIRED", "Only the workspace owner can upgrade a personal workspace to a team workspace.")
		}

		finalName := trimmedName
		if finalName == "" {
			finalName = ws.Name
		}
		upgraded, txErr := tx.ConvertWorkspaceToTeam(ctx, workspaceID, finalName)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.Conflict("ALREADY_TEAM_WORKSPACE", "This workspace is already a team workspace.")
			}
			return fmt.Errorf("convert workspace to team: %w", txErr)
		}
		upgraded.Role = WorkspaceRoleOwner

		// Provision a fresh personal workspace so the owner retains a private scratchpad space.
		freshID := id.NewWorkspace()
		freshPersonal, txErr := tx.CreateWorkspace(ctx, Workspace{
			ID:   freshID,
			Slug: "personal-" + shortSuffix(freshID.String()),
			Name: "我的个人空间",
			Kind: WorkspaceKindPersonal,
		})
		if txErr != nil {
			return fmt.Errorf("create replacement personal workspace: %w", txErr)
		}
		if _, txErr = tx.InsertWorkspaceMember(ctx, WorkspaceMember{
			WorkspaceID: freshPersonal.ID,
			UserID:      actor.UserID,
			Role:        WorkspaceRoleOwner,
		}); txErr != nil {
			return fmt.Errorf("link replacement personal workspace: %w", txErr)
		}
		freshPersonal.Role = WorkspaceRoleOwner

		res = ConvertWorkspaceToTeamResult{
			Workspace:            upgraded,
			NewPersonalWorkspace: freshPersonal,
		}

		return s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: upgraded.ID,
			ActorID:     actor.UserID,
			Action:      "workspace.converted_to_team",
			TargetType:  "workspace",
			TargetID:    upgraded.ID.String(),
			Result:      AuditResultSuccess,
			IPAddr:      meta.IPAddr,
			Details: map[string]any{
				"previousName":           ws.Name,
				"newName":                upgraded.Name,
				"replacementPersonalId":  freshPersonal.ID.String(),
			},
		})
	})
	if err != nil {
		return ConvertWorkspaceToTeamResult{}, err
	}
	return res, nil
}

// DeleteWorkspace dissolves a team workspace (owner only; personal workspaces cannot be deleted).
func (s *Service) DeleteWorkspace(ctx context.Context, actor Actor, workspaceID id.WorkspaceID, meta RequestMeta) error {
	if workspaceID.IsZero() {
		return apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	return s.store.InTx(ctx, func(tx Tx) error {
		ws, txErr := tx.GetWorkspaceByID(ctx, workspaceID)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("WORKSPACE_NOT_FOUND", "Workspace not found.")
			}
			return fmt.Errorf("load workspace: %w", txErr)
		}
		if ws.Kind != WorkspaceKindTeam {
			return apperr.InvalidArgument("PERSONAL_WORKSPACE_PROTECTED", "Personal workspaces cannot be deleted.")
		}
		caller, txErr := tx.GetWorkspaceMember(ctx, workspaceID, actor.UserID)
		if txErr != nil || caller.Role != WorkspaceRoleOwner {
			return apperr.Forbidden("WORKSPACE_OWNER_REQUIRED", "Only the workspace owner can dissolve a team workspace.")
		}
		if txErr = s.recordAuditTx(ctx, tx, AuditEntry{
			ActorID:    actor.UserID,
			Action:     "workspace.deleted",
			TargetType: "workspace",
			TargetID:   workspaceID.String(),
			Result:     AuditResultSuccess,
			IPAddr:     meta.IPAddr,
			Details:    map[string]any{"name": ws.Name, "slug": ws.Slug},
		}); txErr != nil {
			return txErr
		}
		ok, txErr := tx.DeleteWorkspace(ctx, workspaceID)
		if txErr != nil {
			return fmt.Errorf("delete workspace: %w", txErr)
		}
		if !ok {
			return apperr.NotFound("WORKSPACE_NOT_FOUND", "Workspace not found.")
		}
		return nil
	})
}

// ListWorkspaceMembers lists all members of a workspace along with their group memberships.
func (s *Service) ListWorkspaceMembers(ctx context.Context, actor Actor, workspaceID id.WorkspaceID) ([]WorkspaceMemberDetail, error) {
	if workspaceID.IsZero() {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if _, err := s.CheckWorkspaceAccess(ctx, actor.UserID, workspaceID); err != nil {
		return nil, err
	}
	items, err := s.store.ListWorkspaceMembers(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list workspace members: %w", err)
	}
	groupMap, err := s.store.ListWorkspaceGroupMemberships(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list group memberships: %w", err)
	}
	userGroups := make(map[id.UserID][]string)
	for gid, uids := range groupMap {
		for _, uid := range uids {
			userGroups[uid] = append(userGroups[uid], gid)
		}
	}
	for i := range items {
		items[i].GroupIDs = userGroups[items[i].UserID]
		if items[i].GroupIDs == nil {
			items[i].GroupIDs = []string{}
		}
	}
	return items, nil
}

// AddWorkspaceMember directly adds an existing active user to a team workspace.
func (s *Service) AddWorkspaceMember(ctx context.Context, actor Actor, in AddWorkspaceMemberInput) (WorkspaceMemberDetail, error) {
	if in.WorkspaceID.IsZero() {
		return WorkspaceMemberDetail{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if _, err := s.requireWorkspaceAdmin(ctx, actor.UserID, in.WorkspaceID); err != nil {
		return WorkspaceMemberDetail{}, err
	}
	role := in.Role
	if role == "" {
		role = WorkspaceRoleMember
	}
	if role != WorkspaceRoleAdmin && role != WorkspaceRoleMember {
		return WorkspaceMemberDetail{}, apperr.InvalidArgument("INVALID_WORKSPACE_ROLE", "Role must be admin or member.")
	}

	var detail WorkspaceMemberDetail
	err := s.store.InTx(ctx, func(tx Tx) error {
		ws, txErr := tx.GetWorkspaceByID(ctx, in.WorkspaceID)
		if txErr != nil {
			return fmt.Errorf("load workspace: %w", txErr)
		}
		if ws.Kind != WorkspaceKindTeam {
			return apperr.InvalidArgument("PERSONAL_WORKSPACE_SINGLE_USER", "Personal workspaces do not support adding other members.")
		}

		var target User
		switch {
		case !in.UserID.IsZero():
			target, txErr = tx.GetUserByID(ctx, in.UserID)
		case strings.TrimSpace(in.Username) != "":
			target, txErr = tx.GetUserByUsername(ctx, strings.TrimSpace(in.Username))
		default:
			return apperr.InvalidArgument("TARGET_REQUIRED", "Either userId or username is required.")
		}
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("USER_NOT_FOUND", "Target user does not exist.")
			}
			return fmt.Errorf("lookup target user: %w", txErr)
		}
		if !target.IsActive {
			return apperr.InvalidArgument("USER_DISABLED", "Disabled users cannot be added to a workspace.")
		}

		mem, txErr := tx.InsertWorkspaceMember(ctx, WorkspaceMember{
			WorkspaceID: in.WorkspaceID,
			UserID:      target.ID,
			Role:        role,
		})
		if txErr != nil {
			if errors.Is(txErr, ErrAlreadyExists) {
				return apperr.Conflict("ALREADY_MEMBER", "This user is already a member of the workspace.")
			}
			return fmt.Errorf("insert workspace member: %w", txErr)
		}

		detail = WorkspaceMemberDetail{
			WorkspaceID:        in.WorkspaceID,
			UserID:             target.ID,
			Username:           target.Username,
			DisplayName:        target.DisplayName,
			AccountRole:        target.Role,
			WorkspaceRole:      mem.Role,
			IsActive:           target.IsActive,
			ExpiresAt:          target.ExpiresAt,
			MustChangePassword: target.MustChangePassword,
			GroupIDs:           []string{},
			JoinedAt:           mem.CreatedAt,
		}

		return s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: in.WorkspaceID,
			ActorID:     actor.UserID,
			Action:      "workspace.member.added",
			TargetType:  "user",
			TargetID:    target.ID.String(),
			Result:      AuditResultSuccess,
			IPAddr:      in.Meta.IPAddr,
			Details:     map[string]any{"username": target.Username, "role": string(role)},
		})
	})
	if err != nil {
		return WorkspaceMemberDetail{}, err
	}
	return detail, nil
}

// UpdateWorkspaceMemberRole updates a workspace member's role (admin or member).
func (s *Service) UpdateWorkspaceMemberRole(ctx context.Context, actor Actor, workspaceID id.WorkspaceID, targetUserID id.UserID, role WorkspaceRole, meta RequestMeta) (WorkspaceMember, error) {
	if workspaceID.IsZero() || targetUserID.IsZero() {
		return WorkspaceMember{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and user ID are required.")
	}
	if role != WorkspaceRoleAdmin && role != WorkspaceRoleMember {
		return WorkspaceMember{}, apperr.InvalidArgument("INVALID_WORKSPACE_ROLE", "Role must be admin or member.")
	}
	caller, err := s.requireWorkspaceAdmin(ctx, actor.UserID, workspaceID)
	if err != nil {
		return WorkspaceMember{}, err
	}

	var updated WorkspaceMember
	err = s.store.InTx(ctx, func(tx Tx) error {
		target, txErr := tx.GetWorkspaceMember(ctx, workspaceID, targetUserID)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("MEMBER_NOT_FOUND", "Workspace member not found.")
			}
			return fmt.Errorf("load workspace member: %w", txErr)
		}
		if target.Role == WorkspaceRoleOwner {
			return apperr.Forbidden("OWNER_ROLE_PROTECTED", "Use ownership transfer to change the workspace owner.")
		}
		if target.Role == WorkspaceRoleAdmin && caller.Role != WorkspaceRoleOwner {
			return apperr.Forbidden("OWNER_REQUIRED_FOR_ADMIN", "Only the workspace owner can modify another admin's role.")
		}
		updated, txErr = tx.UpdateWorkspaceMemberRole(ctx, workspaceID, targetUserID, role)
		if txErr != nil {
			return fmt.Errorf("update workspace member role: %w", txErr)
		}
		return s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: workspaceID,
			ActorID:     actor.UserID,
			Action:      "workspace.member.role_updated",
			TargetType:  "user",
			TargetID:    targetUserID.String(),
			Result:      AuditResultSuccess,
			IPAddr:      meta.IPAddr,
			Details:     map[string]any{"previousRole": string(target.Role), "newRole": string(role)},
		})
	})
	if err != nil {
		return WorkspaceMember{}, err
	}
	return updated, nil
}

// RemoveWorkspaceMember removes a member from a team workspace and revokes their
// workspace-scoped group memberships and project RBAC grants atomically.
func (s *Service) RemoveWorkspaceMember(ctx context.Context, actor Actor, workspaceID id.WorkspaceID, targetUserID id.UserID, meta RequestMeta) (MemberRemovalHandover, error) {
	if workspaceID.IsZero() || targetUserID.IsZero() {
		return MemberRemovalHandover{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and user ID are required.")
	}
	caller, err := s.requireWorkspaceAdmin(ctx, actor.UserID, workspaceID)
	if err != nil {
		return MemberRemovalHandover{}, err
	}

	var handover MemberRemovalHandover
	var targetUsername string
	err = s.store.InTx(ctx, func(tx Tx) error {
		ws, txErr := tx.GetWorkspaceByID(ctx, workspaceID)
		if txErr != nil {
			return fmt.Errorf("load workspace: %w", txErr)
		}
		if ws.Kind != WorkspaceKindTeam {
			return apperr.InvalidArgument("PERSONAL_WORKSPACE_SINGLE_USER", "Cannot remove members from a personal workspace.")
		}
		target, txErr := tx.GetWorkspaceMember(ctx, workspaceID, targetUserID)
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("MEMBER_NOT_FOUND", "Workspace member not found.")
			}
			return fmt.Errorf("load target member: %w", txErr)
		}
		if target.Role == WorkspaceRoleOwner {
			return apperr.Forbidden("OWNER_CANNOT_BE_REMOVED", "Transfer ownership before removing the workspace owner.")
		}
		if target.Role == WorkspaceRoleAdmin && caller.Role != WorkspaceRoleOwner && actor.UserID != targetUserID {
			return apperr.Forbidden("OWNER_REQUIRED_FOR_ADMIN", "Only the workspace owner can remove an admin.")
		}

		if u, uErr := tx.GetUserByID(ctx, targetUserID); uErr == nil {
			targetUsername = u.Username
		}

		removedGroups, txErr := tx.DeleteUserGroupMembershipsInWorkspace(ctx, workspaceID, targetUserID)
		if txErr != nil {
			return fmt.Errorf("revoke member group memberships: %w", txErr)
		}
		removedRoles, txErr := tx.DeleteUserProjectAssignmentsInWorkspace(ctx, workspaceID, targetUserID)
		if txErr != nil {
			return fmt.Errorf("revoke member project assignments: %w", txErr)
		}
		removedOverrides, txErr := tx.DeleteUserProjectOverridesInWorkspace(ctx, workspaceID, targetUserID)
		if txErr != nil {
			return fmt.Errorf("revoke member permission overrides: %w", txErr)
		}
		if _, txErr = tx.DeleteWorkspaceMember(ctx, workspaceID, targetUserID); txErr != nil {
			return fmt.Errorf("delete workspace member: %w", txErr)
		}

		handover = MemberRemovalHandover{
			RemovedUserID:          targetUserID,
			RemovedGroups:          removedGroups,
			RemovedRoleAssignments: removedRoles,
			RemovedOverrides:       removedOverrides,
		}

		return s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: workspaceID,
			ActorID:     actor.UserID,
			Action:      "workspace.member.removed",
			TargetType:  "user",
			TargetID:    targetUserID.String(),
			Result:      AuditResultSuccess,
			IPAddr:      meta.IPAddr,
			Details: map[string]any{
				"username":               targetUsername,
				"removedGroups":          removedGroups,
				"removedRoleAssignments": removedRoles,
				"removedOverrides":       removedOverrides,
			},
		})
	})
	if err != nil {
		return MemberRemovalHandover{}, err
	}

	s.emitSecurityAlert(ctx, SecurityAlert{
		WorkspaceID: workspaceID,
		ActorID:     actor.UserID,
		EventType:   "security.member_removed",
		Severity:    "info",
		Title:       fmt.Sprintf("成员 %s 已移出团队空间", targetUsername),
		Body:        fmt.Sprintf("已同步回收 %d 个成员组关联、%d 项项目角色授权与 %d 项权限覆盖。", handover.RemovedGroups, handover.RemovedRoleAssignments, handover.RemovedOverrides),
	})
	return handover, nil
}

// CreateWorkspaceInvitation generates a single-use invite link for a team workspace.
func (s *Service) CreateWorkspaceInvitation(ctx context.Context, actor Actor, in CreateInvitationInput) (CreateInvitationResult, error) {
	if in.WorkspaceID.IsZero() {
		return CreateInvitationResult{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if _, err := s.requireWorkspaceAdmin(ctx, actor.UserID, in.WorkspaceID); err != nil {
		return CreateInvitationResult{}, err
	}
	role := in.Role
	if role == "" {
		role = WorkspaceRoleMember
	}
	if role != WorkspaceRoleAdmin && role != WorkspaceRoleMember {
		return CreateInvitationResult{}, apperr.InvalidArgument("INVALID_WORKSPACE_ROLE", "Invitation role must be admin or member.")
	}
	accountRole := in.AccountRole
	if accountRole == "" {
		accountRole = RoleMember
	}
	if accountRole != RoleMember && accountRole != RoleTemporary {
		return CreateInvitationResult{}, apperr.InvalidArgument("INVALID_ACCOUNT_ROLE", "Invitation account role must be member or temporary.")
	}

	hours := in.ExpiresInHours
	if hours <= 0 {
		hours = defaultInvitationHours
	}
	if hours > maxInvitationHours {
		hours = maxInvitationHours
	}
	note := strings.TrimSpace(in.Note)
	if len(note) > maxNoteLen {
		return CreateInvitationResult{}, apperr.InvalidArgument("INVALID_NOTE", "Invitation note must be at most 300 characters.")
	}
	targetUsername := strings.TrimSpace(in.TargetUsername)
	if targetUsername != "" && !usernamePattern.MatchString(targetUsername) {
		return CreateInvitationResult{}, apperr.InvalidArgument("INVALID_USERNAME", "Suggested username format is invalid.")
	}

	now := s.clock.Now().UTC()
	var accountExpiresAt *time.Time
	if in.AccountExpiresAt != nil {
		t := in.AccountExpiresAt.UTC()
		if !t.After(now) {
			return CreateInvitationResult{}, apperr.InvalidArgument("INVALID_EXPIRY", "Temporary account expiration must be in the future.")
		}
		accountExpiresAt = &t
	} else if accountRole == RoleTemporary {
		t := now.Add(7 * 24 * time.Hour)
		accountExpiresAt = &t
	}

	rawToken, err := crypto.RandomToken(invitationTokenBytes)
	if err != nil {
		return CreateInvitationResult{}, fmt.Errorf("generate invitation token: %w", err)
	}

	var created WorkspaceInvitation
	err = s.store.InTx(ctx, func(tx Tx) error {
		ws, txErr := tx.GetWorkspaceByID(ctx, in.WorkspaceID)
		if txErr != nil {
			return fmt.Errorf("load workspace: %w", txErr)
		}
		if ws.Kind != WorkspaceKindTeam {
			return apperr.InvalidArgument("PERSONAL_WORKSPACE_SINGLE_USER", "Cannot create invitations for a personal workspace.")
		}

		created, txErr = tx.CreateWorkspaceInvitation(ctx, WorkspaceInvitation{
			ID:               id.NewInvitation(),
			WorkspaceID:      in.WorkspaceID,
			WorkspaceName:    ws.Name,
			TokenHash:        crypto.HashToken(rawToken),
			Role:             role,
			AccountRole:      accountRole,
			TargetUsername:   targetUsername,
			Note:             note,
			ExpiresAt:        now.Add(time.Duration(hours) * time.Hour),
			AccountExpiresAt: accountExpiresAt,
			CreatedBy:        actor.UserID,
			CreatedByName:    actor.Username,
		})
		if txErr != nil {
			return fmt.Errorf("create workspace invitation: %w", txErr)
		}
		return s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: in.WorkspaceID,
			ActorID:     actor.UserID,
			Action:      "workspace.invitation.created",
			TargetType:  "invitation",
			TargetID:    created.ID,
			Result:      AuditResultSuccess,
			IPAddr:      in.Meta.IPAddr,
			Details:     map[string]any{"role": string(role), "accountRole": string(accountRole)},
		})
	})
	if err != nil {
		return CreateInvitationResult{}, err
	}
	return CreateInvitationResult{Invitation: created, RawToken: rawToken}, nil
}

// ListWorkspaceInvitations returns invitations created for a workspace.
func (s *Service) ListWorkspaceInvitations(ctx context.Context, actor Actor, workspaceID id.WorkspaceID) ([]WorkspaceInvitation, error) {
	if workspaceID.IsZero() {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if _, err := s.requireWorkspaceAdmin(ctx, actor.UserID, workspaceID); err != nil {
		return nil, err
	}
	items, err := s.store.ListWorkspaceInvitations(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list workspace invitations: %w", err)
	}
	return items, nil
}

// RevokeWorkspaceInvitation revokes a pending invitation link.
func (s *Service) RevokeWorkspaceInvitation(ctx context.Context, actor Actor, workspaceID id.WorkspaceID, invitationID string, meta RequestMeta) error {
	if workspaceID.IsZero() || !id.ValidInvitation(invitationID) {
		return apperr.InvalidArgument("INVALID_ID", "Valid workspace ID and invitation ID are required.")
	}
	if _, err := s.requireWorkspaceAdmin(ctx, actor.UserID, workspaceID); err != nil {
		return err
	}
	now := s.clock.Now().UTC()
	return s.store.InTx(ctx, func(tx Tx) error {
		ok, txErr := tx.RevokeWorkspaceInvitation(ctx, workspaceID, invitationID, now)
		if txErr != nil {
			return fmt.Errorf("revoke workspace invitation: %w", txErr)
		}
		if !ok {
			return apperr.NotFound("INVITATION_NOT_FOUND", "Pending invitation not found.")
		}
		return s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: workspaceID,
			ActorID:     actor.UserID,
			Action:      "workspace.invitation.revoked",
			TargetType:  "invitation",
			TargetID:    invitationID,
			Result:      AuditResultSuccess,
			IPAddr:      meta.IPAddr,
		})
	})
}

// GetInvitationPreview resolves safe metadata for an invitation link before acceptance.
func (s *Service) GetInvitationPreview(ctx context.Context, rawToken string) (InvitationPreview, error) {
	rawToken = strings.TrimSpace(rawToken)
	if len(rawToken) < 16 {
		return InvitationPreview{}, apperr.NotFound("INVITATION_NOT_FOUND", "Invitation link is invalid or expired.")
	}
	inv, err := s.store.GetWorkspaceInvitationByTokenHash(ctx, crypto.HashToken(rawToken))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return InvitationPreview{}, apperr.NotFound("INVITATION_NOT_FOUND", "Invitation link is invalid or expired.")
		}
		return InvitationPreview{}, fmt.Errorf("load invitation: %w", err)
	}
	now := s.clock.Now().UTC()
	status, valid := invitationStatus(inv, now)
	return InvitationPreview{
		ID:               inv.ID,
		WorkspaceID:      inv.WorkspaceID,
		WorkspaceName:    inv.WorkspaceName,
		Role:             inv.Role,
		AccountRole:      inv.AccountRole,
		TargetUsername:   inv.TargetUsername,
		Note:             inv.Note,
		InvitedBy:        inv.CreatedByName,
		ExpiresAt:        inv.ExpiresAt,
		AccountExpiresAt: inv.AccountExpiresAt,
		Valid:            valid,
		Status:           status,
	}, nil
}

// AcceptWorkspaceInvitation consumes a pending invitation, either joining an existing
// signed-in account or creating a new local collaborator account and signing them in.
func (s *Service) AcceptWorkspaceInvitation(ctx context.Context, in AcceptInvitationInput) (AcceptInvitationResult, error) {
	rawToken := strings.TrimSpace(in.RawToken)
	if len(rawToken) < 16 {
		return AcceptInvitationResult{}, apperr.NotFound("INVITATION_NOT_FOUND", "Invitation link is invalid or expired.")
	}

	var passwordHash string
	var rawSessionToken string
	var username, displayName string
	creatingAccount := in.Actor == nil || in.Actor.UserID.IsZero()
	if creatingAccount {
		username = strings.TrimSpace(in.Username)
		if !usernamePattern.MatchString(username) {
			return AcceptInvitationResult{}, apperr.InvalidArgument("INVALID_USERNAME", "Username must be 3-64 characters using letters, digits, '.', '_', or '-'.")
		}
		if len(in.Password) < minPasswordLen || len(in.Password) > maxPasswordLen {
			return AcceptInvitationResult{}, apperr.InvalidArgument("INVALID_PASSWORD", "Password must be between 8 and 128 characters.")
		}
		displayName = strings.TrimSpace(in.DisplayName)
		if displayName == "" {
			displayName = username
		}
		if len(displayName) > 100 {
			return AcceptInvitationResult{}, apperr.InvalidArgument("INVALID_DISPLAY_NAME", "Display name must be at most 100 characters.")
		}
		var err error
		passwordHash, err = crypto.HashPassword(in.Password)
		if err != nil {
			return AcceptInvitationResult{}, fmt.Errorf("hash invitation password: %w", err)
		}
		rawSessionToken, err = crypto.RandomToken(sessionTokenBytes)
		if err != nil {
			return AcceptInvitationResult{}, fmt.Errorf("generate session token: %w", err)
		}
	}

	now := s.clock.Now().UTC()
	var res AcceptInvitationResult
	err := s.store.InTx(ctx, func(tx Tx) error {
		inv, txErr := tx.GetWorkspaceInvitationByTokenHash(ctx, crypto.HashToken(rawToken))
		if txErr != nil {
			if errors.Is(txErr, ErrNotFound) {
				return apperr.NotFound("INVITATION_NOT_FOUND", "Invitation link is invalid or expired.")
			}
			return fmt.Errorf("load invitation: %w", txErr)
		}
		status, valid := invitationStatus(inv, now)
		if !valid {
			return apperr.Conflict("INVITATION_"+strings.ToUpper(status), "This invitation is no longer valid.")
		}

		ws, txErr := tx.GetWorkspaceByID(ctx, inv.WorkspaceID)
		if txErr != nil {
			return fmt.Errorf("load invited workspace: %w", txErr)
		}

		var joinedUser User
		if creatingAccount {
			newUserID := id.NewUser()
			joinedUser, txErr = tx.CreateUser(ctx, User{
				ID:           newUserID,
				Username:     username,
				DisplayName:  displayName,
				PasswordHash: passwordHash,
				Role:         inv.AccountRole,
				IsActive:     true,
				ExpiresAt:    inv.AccountExpiresAt,
			})
			if txErr != nil {
				if errors.Is(txErr, ErrAlreadyExists) {
					return apperr.Conflict("USERNAME_TAKEN", "This username is already registered. Sign in first to accept with an existing account.")
				}
				return fmt.Errorf("create invited user: %w", txErr)
			}
			personalWSID := id.NewWorkspace()
			if _, txErr = tx.CreateWorkspace(ctx, Workspace{
				ID:   personalWSID,
				Slug: "personal-" + shortSuffix(newUserID.String()),
				Name: displayName + " 的个人空间",
				Kind: WorkspaceKindPersonal,
			}); txErr != nil {
				return fmt.Errorf("create invited personal workspace: %w", txErr)
			}
			if _, txErr = tx.InsertWorkspaceMember(ctx, WorkspaceMember{
				WorkspaceID: personalWSID,
				UserID:      joinedUser.ID,
				Role:        WorkspaceRoleOwner,
			}); txErr != nil {
				return fmt.Errorf("link invited personal workspace: %w", txErr)
			}
			sess, sErr := tx.CreateUserSession(ctx, Session{
				ID:         id.NewSession(),
				UserID:     joinedUser.ID,
				TokenHash:  crypto.HashToken(rawSessionToken),
				UserAgent:  in.Meta.UserAgent,
				IPAddr:     in.Meta.IPAddr,
				ExpiresAt:  now.Add(s.cfg.SessionTTL),
				LastSeenAt: now,
			})
			if sErr != nil {
				return fmt.Errorf("create invited user session: %w", sErr)
			}
			res.Session = &sess
			res.RawSessionToken = rawSessionToken
			res.CreatedAccount = true
		} else {
			joinedUser, txErr = tx.GetUserByID(ctx, in.Actor.UserID)
			if txErr != nil {
				return fmt.Errorf("load signed-in user: %w", txErr)
			}
			if !joinedUser.IsActive || (joinedUser.ExpiresAt != nil && !joinedUser.ExpiresAt.After(now)) {
				return apperr.Forbidden("ACCOUNT_UNAVAILABLE", "Account is disabled or expired.")
			}
		}

		if _, txErr = tx.InsertWorkspaceMember(ctx, WorkspaceMember{
			WorkspaceID: inv.WorkspaceID,
			UserID:      joinedUser.ID,
			Role:        inv.Role,
		}); txErr != nil {
			if errors.Is(txErr, ErrAlreadyExists) {
				return apperr.Conflict("ALREADY_MEMBER", "You are already a member of this workspace.")
			}
			return fmt.Errorf("join invited workspace: %w", txErr)
		}

		ok, txErr := tx.AcceptWorkspaceInvitation(ctx, inv.ID, joinedUser.ID, now)
		if txErr != nil {
			return fmt.Errorf("mark invitation accepted: %w", txErr)
		}
		if !ok {
			return apperr.Conflict("INVITATION_CONSUMED", "This invitation has already been used.")
		}

		ws.Role = inv.Role
		res.Workspace = ws
		res.User = joinedUser

		return s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: inv.WorkspaceID,
			ActorID:     joinedUser.ID,
			Action:      "workspace.invitation.accepted",
			TargetType:  "invitation",
			TargetID:    inv.ID,
			Result:      AuditResultSuccess,
			IPAddr:      in.Meta.IPAddr,
			Details:     map[string]any{"username": joinedUser.Username, "role": string(inv.Role), "createdAccount": creatingAccount},
		})
	})
	if err != nil {
		return AcceptInvitationResult{}, err
	}
	return res, nil
}

func (s *Service) requireWorkspaceAdmin(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) (WorkspaceMember, error) {
	member, err := s.CheckWorkspaceAccess(ctx, actorID, workspaceID)
	if err != nil {
		return WorkspaceMember{}, err
	}
	if member.Role != WorkspaceRoleOwner && member.Role != WorkspaceRoleAdmin {
		return WorkspaceMember{}, apperr.Forbidden("WORKSPACE_ADMIN_REQUIRED", "Workspace owner or administrator permission is required.")
	}
	return member, nil
}

func isValidUserRole(role UserRole) bool {
	switch role {
	case RoleSuperAdmin, RoleMember, RoleTemporary:
		return true
	default:
		return false
	}
}

func invitationStatus(inv WorkspaceInvitation, now time.Time) (string, bool) {
	if inv.RevokedAt != nil {
		return "revoked", false
	}
	if inv.AcceptedAt != nil {
		return "accepted", false
	}
	if !inv.ExpiresAt.After(now) {
		return "expired", false
	}
	return "pending", true
}

func shortSuffix(raw string) string {
	if len(raw) <= 8 {
		return strings.ToLower(raw)
	}
	return strings.ToLower(raw[len(raw)-8:])
}

func makeWorkspaceSlug(name string, wsID id.WorkspaceID) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevDash = false
		case !prevDash && b.Len() > 0:
			b.WriteByte('-')
			prevDash = true
		}
		if b.Len() >= 48 {
			break
		}
	}
	base := strings.Trim(b.String(), "-")
	if base == "" {
		base = "team"
	}
	return base + "-" + shortSuffix(wsID.String())
}
