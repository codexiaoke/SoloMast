// Package access implements local user authentication, TOTP second-factor
// enrollment and verification, session lifecycle management, brute-force rate
// limiting, workspace membership authorization, and redacted security auditing.
package access

import (
	"context"
	"errors"
	"time"

	"solomast/internal/platform/id"
)

// Sentinel errors returned by Store implementations and mapped by Service.
var (
	// ErrNotFound reports that the requested access entity does not exist.
	ErrNotFound = errors.New("access: not found")
	// ErrAlreadyExists reports a uniqueness violation on user or workspace creation.
	ErrAlreadyExists = errors.New("access: already exists")
	// ErrAlreadyBootstrapped reports that initial administrator bootstrap already completed.
	ErrAlreadyBootstrapped = errors.New("access: already bootstrapped")
	// ErrTOTPAlreadyEnabled reports that TOTP is already active for the user.
	ErrTOTPAlreadyEnabled = errors.New("access: totp already enabled")
	// ErrTOTPNotPending reports that no pending TOTP enrollment exists to confirm.
	ErrTOTPNotPending = errors.New("access: totp not pending")
	// ErrSecretInUse reports that a secret is still referenced by a model or service.
	ErrSecretInUse = errors.New("access: secret in use")
)

// UserRole classifies a user's panel-wide account level.
type UserRole string

const (
	// RoleSuperAdmin is the primary self-hosted panel administrator.
	RoleSuperAdmin UserRole = "super_admin"
	// RoleMember is a standard collaborator account.
	RoleMember UserRole = "member"
	// RoleTemporary is a time-bounded or restricted guest account.
	RoleTemporary UserRole = "temporary"
)

// WorkspaceKind distinguishes personal spaces from shared team spaces.
type WorkspaceKind string

const (
	// WorkspaceKindPersonal is a user's private workspace.
	WorkspaceKindPersonal WorkspaceKind = "personal"
	// WorkspaceKindTeam is a collaborative workspace shared among members.
	WorkspaceKindTeam WorkspaceKind = "team"
)

// WorkspaceRole defines a user's role within a specific workspace.
type WorkspaceRole string

const (
	// WorkspaceRoleOwner has full ownership over a workspace.
	WorkspaceRoleOwner WorkspaceRole = "owner"
	// WorkspaceRoleAdmin manages workspace members, settings, and resources.
	WorkspaceRoleAdmin WorkspaceRole = "admin"
	// WorkspaceRoleMember creates ideas/projects and participates in authorized work.
	WorkspaceRoleMember WorkspaceRole = "member"
)

// LoginStatus describes whether password authentication completed or needs TOTP.
type LoginStatus string

const (
	// LoginStatusAuthenticated indicates a session cookie has been issued.
	LoginStatusAuthenticated LoginStatus = "authenticated"
	// LoginStatusTOTPRequired indicates the caller must complete the TOTP challenge.
	LoginStatusTOTPRequired LoginStatus = "totp_required"
)

// AuditResult classifies the outcome of an audited security action.
type AuditResult string

const (
	// AuditResultSuccess indicates the action succeeded.
	AuditResultSuccess AuditResult = "success"
	// AuditResultDenied indicates authorization or policy rejected the action.
	AuditResultDenied AuditResult = "denied"
	// AuditResultFailed indicates authentication or execution failed.
	AuditResultFailed AuditResult = "failed"
)

// User represents a persisted SoloMast account.
type User struct {
	ID                 id.UserID
	Username           string
	DisplayName        string
	PasswordHash       string
	Role               UserRole
	IsActive           bool
	ExpiresAt          *time.Time
	MustChangePassword bool
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// Workspace represents a workspace together with the caller's role in it.
type Workspace struct {
	ID        id.WorkspaceID
	Slug      string
	Name      string
	Kind      WorkspaceKind
	Role      WorkspaceRole
	CreatedAt time.Time
	UpdatedAt time.Time
}

// WorkspaceMember represents a user's membership record inside a workspace.
type WorkspaceMember struct {
	WorkspaceID id.WorkspaceID
	UserID      id.UserID
	Role        WorkspaceRole
	CreatedAt   time.Time
}

// Session represents a persisted browser or client login session.
type Session struct {
	ID         id.SessionID
	UserID     id.UserID
	TokenHash  string
	UserAgent  string
	IPAddr     string
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	LastSeenAt time.Time
	CreatedAt  time.Time
}

// TOTPConfig stores a user's encrypted TOTP enrollment and replay state.
type TOTPConfig struct {
	UserID            id.UserID
	SecretCiphertext  string
	Enabled           bool
	RecoveryCodesHash []string
	LastUsedStep      *int64
	ConfirmedAt       *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// AuthChallenge stores a single-use short-lived challenge for second-factor login.
type AuthChallenge struct {
	TokenHash  string
	UserID     id.UserID
	Purpose    string
	IPAddr     string
	UserAgent  string
	Attempts   int32
	ExpiresAt  time.Time
	ConsumedAt *time.Time
	CreatedAt  time.Time
}

// SystemSettings holds singleton panel bootstrap and secure entry configuration.
type SystemSettings struct {
	AdminEntryPath     string
	BootstrappedAt     *time.Time
	BootstrappedBy     id.UserID
	DefaultWorkspaceID id.WorkspaceID
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// AuditEntry describes an immutable security audit event to persist.
type AuditEntry struct {
	ID          id.AuditID
	WorkspaceID id.WorkspaceID
	OperationID id.OperationID
	ActorID     id.UserID
	Action      string
	TargetType  string
	TargetID    string
	Result      AuditResult
	IPAddr      string
	Details     map[string]any
}

// AuditLogRecord represents a persisted security audit entry enriched with actor labels.
type AuditLogRecord struct {
	ID               id.AuditID
	WorkspaceID      id.WorkspaceID
	OperationID      id.OperationID
	ActorID          id.UserID
	ActorUsername    string
	ActorDisplayName string
	Action           string
	TargetType       string
	TargetID         string
	Result           AuditResult
	IPAddr           string
	Details          map[string]any
	CreatedAt        time.Time
}

// ListAuditLogsFilter narrows workspace security audit log queries.
type ListAuditLogsFilter struct {
	WorkspaceID       id.WorkspaceID
	ActorID           id.UserID
	IncludeGlobalAuth bool
	ActionPrefix      string
	Result            *AuditResult
	Query             string
	Limit             int
	Offset            int
}

// AuditLogPage bundles paginated security audit log entries.
type AuditLogPage struct {
	Items  []AuditLogRecord
	Total  int64
	Limit  int
	Offset int
}

// SecurityAlert describes a high-signal authentication or account security event.
type SecurityAlert struct {
	WorkspaceID id.WorkspaceID
	ActorID     id.UserID
	EventType   string
	Severity    string
	Title       string
	Body        string
}

// SecurityAlertHook forwards authentication and account security events to the notification center.
type SecurityAlertHook func(ctx context.Context, alert SecurityAlert)

// Actor identifies an authenticated caller attached to a request context.
type Actor struct {
	UserID    id.UserID
	SessionID id.SessionID
	Username  string
	Role      UserRole
}

// RequestMeta carries sanitized transport metadata for sessions and audit logs.
type RequestMeta struct {
	IPAddr    string
	UserAgent string
}

// Store defines the persistence boundary required by the access domain.
type Store interface {
	Tx
	InTx(ctx context.Context, fn func(Tx) error) error
}

// Tx defines transactional persistence operations owned by the access domain.
type Tx interface {
	TeamTx
	GetSystemSettings(ctx context.Context) (SystemSettings, error)
	InsertSystemSettings(ctx context.Context, settings SystemSettings) (SystemSettings, error)

	CreateUser(ctx context.Context, user User) (User, error)
	GetUserByID(ctx context.Context, userID id.UserID) (User, error)
	GetUserByUsername(ctx context.Context, username string) (User, error)
	UpdateUserPassword(ctx context.Context, userID id.UserID, passwordHash string) (bool, error)

	CreateWorkspace(ctx context.Context, ws Workspace) (Workspace, error)
	InsertWorkspaceMember(ctx context.Context, member WorkspaceMember) (WorkspaceMember, error)
	GetWorkspaceMember(ctx context.Context, workspaceID id.WorkspaceID, userID id.UserID) (WorkspaceMember, error)
	ListWorkspacesForUser(ctx context.Context, userID id.UserID) ([]Workspace, error)

	GetUserTOTP(ctx context.Context, userID id.UserID) (TOTPConfig, error)
	UpsertPendingUserTOTP(ctx context.Context, userID id.UserID, secretCiphertext string) (TOTPConfig, error)
	ConfirmUserTOTP(ctx context.Context, userID id.UserID, recoveryHashes []string, step int64, confirmedAt time.Time) (TOTPConfig, error)
	UpdateUserTOTPLastUsedStep(ctx context.Context, userID id.UserID, step int64) (bool, error)
	UpdateUserTOTPRecoveryCodes(ctx context.Context, userID id.UserID, recoveryHashes []string) error
	DeleteUserTOTP(ctx context.Context, userID id.UserID) (bool, error)

	CreateUserSession(ctx context.Context, session Session) (Session, error)
	GetActiveSessionByTokenHash(ctx context.Context, tokenHash string, now time.Time) (Session, error)
	TouchUserSession(ctx context.Context, sessionID id.SessionID, lastSeenAt time.Time) error
	ListActiveUserSessions(ctx context.Context, userID id.UserID, now time.Time) ([]Session, error)
	RevokeUserSession(ctx context.Context, sessionID id.SessionID, userID id.UserID, revokedAt time.Time) (bool, error)
	RevokeOtherUserSessions(ctx context.Context, userID id.UserID, keepSessionID id.SessionID, revokedAt time.Time) (int64, error)

	CreateAuthChallenge(ctx context.Context, challenge AuthChallenge) (AuthChallenge, error)
	GetAuthChallengeByTokenHash(ctx context.Context, tokenHash string) (AuthChallenge, error)
	IncrementAuthChallengeAttempts(ctx context.Context, tokenHash string) (int32, error)
	ConsumeAuthChallenge(ctx context.Context, tokenHash string, consumedAt time.Time) (bool, error)

	InsertAuditLog(ctx context.Context, entry AuditEntry) error
	ListAuditLogs(ctx context.Context, filter ListAuditLogsFilter) ([]AuditLogRecord, int64, error)

	CreateSecret(ctx context.Context, secret SecretRecord) (SecretRecord, error)
	GetSecret(ctx context.Context, workspaceID id.WorkspaceID, secretID id.SecretID) (SecretRecord, error)
	ListSecretsVisibleToUser(ctx context.Context, workspaceID id.WorkspaceID, userID id.UserID, kind SecretKind) ([]SecretSummary, error)
	DeleteSecret(ctx context.Context, workspaceID id.WorkspaceID, secretID id.SecretID) (bool, error)
}
