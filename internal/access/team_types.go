package access

import (
	"context"
	"time"

	"solomast/internal/platform/id"
)

// ProjectRole classifies a built-in project collaboration role template.
type ProjectRole string

const (
	// ProjectRoleLead manages project delivery, docs, tasks, and dev deployments.
	ProjectRoleLead ProjectRole = "lead"
	// ProjectRoleDeveloper writes code, edits docs/tasks, reviews PRs, and deploys to dev.
	ProjectRoleDeveloper ProjectRole = "developer"
	// ProjectRoleOperator manages dev environments and deployments (prod requires explicit grant).
	ProjectRoleOperator ProjectRole = "operator"
	// ProjectRoleTester verifies work items, handles feedback/errors, and uses dev environments.
	ProjectRoleTester ProjectRole = "tester"
	// ProjectRoleGuest has read-only access to explicitly shared project overview and items.
	ProjectRoleGuest ProjectRole = "guest"
)

// ProjectSubjectType identifies whether a project role assignment targets a user or a member group.
type ProjectSubjectType string

const (
	// SubjectTypeUser targets an individual workspace member.
	SubjectTypeUser ProjectSubjectType = "user"
	// SubjectTypeGroup targets a workspace member group.
	SubjectTypeGroup ProjectSubjectType = "group"
)

// PermissionEffect specifies whether an individual override grants or blocks a permission.
type PermissionEffect string

const (
	// PermissionEffectAllow explicitly grants a permission to a user on a project.
	PermissionEffectAllow PermissionEffect = "allow"
	// PermissionEffectDeny explicitly blocks a permission regardless of role or group grants.
	PermissionEffectDeny PermissionEffect = "deny"
)

// ProjectPermission identifies a fine-grained project capability (PRD §8.3).
type ProjectPermission string

// Built-in fine-grained project permissions enforced by the RBAC engine.
const (
	PermProjectRead             ProjectPermission = "project.read"
	PermProjectDocsEdit         ProjectPermission = "project.docs.edit"
	PermProjectTasksEdit        ProjectPermission = "project.tasks.edit"
	PermProjectGitWrite         ProjectPermission = "project.git.write"
	PermProjectPRReview         ProjectPermission = "project.pr.review"
	PermProjectEnvDev           ProjectPermission = "project.env.dev"
	PermProjectEnvProd          ProjectPermission = "project.env.prod"
	PermProjectDeployDev        ProjectPermission = "project.deploy.dev"
	PermProjectDeployProd       ProjectPermission = "project.deploy.prod"
	PermProjectFeedbackHandle   ProjectPermission = "project.feedback.handle"
	PermProjectErrorsHandle     ProjectPermission = "project.errors.handle"
	PermProjectSecretsReadPlain ProjectPermission = "project.secrets.read_plain"
	PermProjectAdmin            ProjectPermission = "project.admin"
)

// UserAdminSummary represents a local account row for super-admin account management.
type UserAdminSummary struct {
	User
	TOTPEnabled        bool
	WorkspaceCount     int64
	ActiveSessionCount int64
}

// WorkspaceMemberDetail enriches workspace membership with user identity and group IDs.
type WorkspaceMemberDetail struct {
	WorkspaceID        id.WorkspaceID
	UserID             id.UserID
	Username           string
	DisplayName        string
	AccountRole        UserRole
	WorkspaceRole      WorkspaceRole
	IsActive           bool
	ExpiresAt          *time.Time
	MustChangePassword bool
	GroupIDs           []string
	JoinedAt           time.Time
}

// WorkspaceInvitation represents a single-use link inviting a collaborator to a workspace.
type WorkspaceInvitation struct {
	ID               string
	WorkspaceID      id.WorkspaceID
	WorkspaceName    string
	TokenHash        string
	Role             WorkspaceRole
	AccountRole      UserRole
	TargetUsername   string
	Note             string
	ExpiresAt        time.Time
	AccountExpiresAt *time.Time
	CreatedBy        id.UserID
	CreatedByName    string
	AcceptedBy       id.UserID
	AcceptedAt       *time.Time
	RevokedAt        *time.Time
	CreatedAt        time.Time
}

// InvitationPreview exposes safe non-secret metadata for a pending invitation link.
type InvitationPreview struct {
	ID               string
	WorkspaceID      id.WorkspaceID
	WorkspaceName    string
	Role             WorkspaceRole
	AccountRole      UserRole
	TargetUsername   string
	Note             string
	InvitedBy        string
	ExpiresAt        time.Time
	AccountExpiresAt *time.Time
	Valid            bool
	Status           string
}

// MemberGroup represents a reusable collaborator group within a workspace.
type MemberGroup struct {
	ID                   string
	WorkspaceID          id.WorkspaceID
	Name                 string
	Description          string
	CreatedBy            id.UserID
	MemberUserIDs        []id.UserID
	AssignedProjectCount int64
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

// ProjectRoleAssignment binds a user or member group to a project role template.
type ProjectRoleAssignment struct {
	ID           string
	WorkspaceID  id.WorkspaceID
	ProjectID    id.ProjectID
	SubjectType  ProjectSubjectType
	SubjectID    string
	SubjectLabel string
	Role         ProjectRole
	ExpiresAt    *time.Time
	GrantedBy    id.UserID
	CreatedAt    time.Time
}

// ProjectPermissionOverride grants or explicitly denies a single permission for a user on a project.
type ProjectPermissionOverride struct {
	ID          string
	WorkspaceID id.WorkspaceID
	ProjectID   id.ProjectID
	UserID      id.UserID
	Username    string
	DisplayName string
	Permission  ProjectPermission
	Effect      PermissionEffect
	Reason      string
	ExpiresAt   *time.Time
	GrantedBy   id.UserID
	CreatedAt   time.Time
}

// PermissionMeta describes a single project permission in the RBAC catalog.
type PermissionMeta struct {
	Key         ProjectPermission
	Label       string
	Category    string
	Sensitive   bool
	Description string
}

// RoleMeta describes a built-in project role template and its default permissions.
type RoleMeta struct {
	Role        ProjectRole
	Label       string
	Description string
	Permissions []ProjectPermission
}

// PermissionSource traces why a permission is granted or denied.
type PermissionSource struct {
	Kind      string
	Label     string
	Effect    string
	Reason    string
	ExpiresAt *time.Time
}

// ProjectPermissionDecision summarizes the effective decision for one permission.
type ProjectPermissionDecision struct {
	Permission ProjectPermission
	Label      string
	Category   string
	Sensitive  bool
	Allowed    bool
	DeniedBy   string
	ExpiresAt  *time.Time
	Sources    []PermissionSource
}

// ProjectPermissionEvaluation captures effective project visibility and every permission decision.
type ProjectPermissionEvaluation struct {
	CanView          bool
	VisibilitySource string
	Decisions        []ProjectPermissionDecision
}

// PermissionPreviewChange highlights a permission that changes between before and after states.
type PermissionPreviewChange struct {
	Permission ProjectPermission
	Label      string
	Before     bool
	After      bool
	Summary    string
}

// ProjectAccessSummary bundles all RBAC assignments, overrides, and catalog metadata for a project.
type ProjectAccessSummary struct {
	ProjectID   id.ProjectID
	Visibility  string
	Assignments []ProjectRoleAssignment
	Overrides   []ProjectPermissionOverride
	Roles       []RoleMeta
	Permissions []PermissionMeta
}

// PermissionPreviewInput describes hypothetical RBAC edits to simulate before saving.
type PermissionPreviewInput struct {
	WorkspaceID           id.WorkspaceID
	ProjectID             id.ProjectID
	TargetUserID          id.UserID
	ProjectVisibility     string
	ProjectCreatorID      id.UserID
	HypotheticalVis       string
	AddAssignments        []ProjectRoleAssignment
	RemoveAssignmentIDs   []string
	AddOverrides          []ProjectPermissionOverride
	RemoveOverrideIDs     []string
	RemoveFromGroupIDs    []string
	AddToGroupIDs         []string
}

// PermissionPreviewResult compares current and simulated effective permissions for one member.
type PermissionPreviewResult struct {
	TargetUserID     id.UserID
	TargetUsername   string
	TargetDisplay    string
	WorkspaceRole    WorkspaceRole
	Before           ProjectPermissionEvaluation
	After            ProjectPermissionEvaluation
	Changes          []PermissionPreviewChange
}

// MemberRemovalHandover summarizes revoked grants when removing a member from a workspace.
type MemberRemovalHandover struct {
	RemovedUserID          id.UserID
	RemovedGroups          int64
	RemovedRoleAssignments int64
	RemovedOverrides       int64
}

// TeamTx defines transactional persistence operations for multi-user, workspaces,
// invitations, member groups, and project RBAC.
type TeamTx interface {
	ListUsers(ctx context.Context, now time.Time) ([]UserAdminSummary, error)
	UpdateUserAdmin(ctx context.Context, user User) (User, error)
	ResetUserPassword(ctx context.Context, userID id.UserID, passwordHash string) (bool, error)
	RevokeAllUserSessions(ctx context.Context, userID id.UserID, revokedAt time.Time) error

	GetWorkspaceByID(ctx context.Context, workspaceID id.WorkspaceID) (Workspace, error)
	UpdateWorkspaceName(ctx context.Context, workspaceID id.WorkspaceID, name string) (Workspace, error)
	ConvertWorkspaceToTeam(ctx context.Context, workspaceID id.WorkspaceID, name string) (Workspace, error)
	DeleteWorkspace(ctx context.Context, workspaceID id.WorkspaceID) (bool, error)
	ListWorkspaceMembers(ctx context.Context, workspaceID id.WorkspaceID) ([]WorkspaceMemberDetail, error)
	UpdateWorkspaceMemberRole(ctx context.Context, workspaceID id.WorkspaceID, userID id.UserID, role WorkspaceRole) (WorkspaceMember, error)
	DeleteWorkspaceMember(ctx context.Context, workspaceID id.WorkspaceID, userID id.UserID) (bool, error)
	DeleteUserGroupMembershipsInWorkspace(ctx context.Context, workspaceID id.WorkspaceID, userID id.UserID) (int64, error)
	DeleteUserProjectAssignmentsInWorkspace(ctx context.Context, workspaceID id.WorkspaceID, userID id.UserID) (int64, error)
	DeleteUserProjectOverridesInWorkspace(ctx context.Context, workspaceID id.WorkspaceID, userID id.UserID) (int64, error)

	CreateWorkspaceInvitation(ctx context.Context, inv WorkspaceInvitation) (WorkspaceInvitation, error)
	ListWorkspaceInvitations(ctx context.Context, workspaceID id.WorkspaceID) ([]WorkspaceInvitation, error)
	GetWorkspaceInvitationByTokenHash(ctx context.Context, tokenHash string) (WorkspaceInvitation, error)
	AcceptWorkspaceInvitation(ctx context.Context, invID string, userID id.UserID, acceptedAt time.Time) (bool, error)
	RevokeWorkspaceInvitation(ctx context.Context, workspaceID id.WorkspaceID, invID string, revokedAt time.Time) (bool, error)

	CreateMemberGroup(ctx context.Context, grp MemberGroup) (MemberGroup, error)
	GetMemberGroup(ctx context.Context, workspaceID id.WorkspaceID, groupID string) (MemberGroup, error)
	ListMemberGroups(ctx context.Context, workspaceID id.WorkspaceID) ([]MemberGroup, error)
	UpdateMemberGroup(ctx context.Context, grp MemberGroup) (MemberGroup, error)
	DeleteMemberGroup(ctx context.Context, workspaceID id.WorkspaceID, groupID string) (bool, error)
	ListWorkspaceGroupMemberships(ctx context.Context, workspaceID id.WorkspaceID) (map[string][]id.UserID, error)
	ListUserGroupIDs(ctx context.Context, workspaceID id.WorkspaceID, userID id.UserID) ([]string, error)
	ClearMemberGroupMembers(ctx context.Context, workspaceID id.WorkspaceID, groupID string) error
	InsertMemberGroupMember(ctx context.Context, workspaceID id.WorkspaceID, groupID string, userID, addedBy id.UserID) error
	DeleteProjectAssignmentsForGroup(ctx context.Context, workspaceID id.WorkspaceID, groupID string) error

	CreateProjectRoleAssignment(ctx context.Context, a ProjectRoleAssignment) (ProjectRoleAssignment, error)
	ListProjectRoleAssignments(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID) ([]ProjectRoleAssignment, error)
	DeleteProjectRoleAssignment(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, assignmentID string) (bool, error)

	UpsertProjectPermissionOverride(ctx context.Context, o ProjectPermissionOverride) (ProjectPermissionOverride, error)
	ListProjectPermissionOverrides(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID) ([]ProjectPermissionOverride, error)
	DeleteProjectPermissionOverride(ctx context.Context, workspaceID id.WorkspaceID, projectID id.ProjectID, overrideID string) (bool, error)
}
