package access

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

const (
	maxSecretNameLen        = 80
	maxSecretDescriptionLen = 500
	maxSecretValueLen       = 8192
)

// SecretScope defines who within a workspace can use an encrypted secret.
type SecretScope string

const (
	// SecretScopePersonal restricts a secret strictly to its owning user.
	SecretScopePersonal SecretScope = "personal"
	// SecretScopeWorkspace shares a secret among authorized workspace members.
	SecretScopeWorkspace SecretScope = "workspace"
	// SecretScopeProject scopes a secret to a project.
	SecretScopeProject SecretScope = "project"
	// SecretScopeEnvironment scopes a secret to a specific project environment.
	SecretScopeEnvironment SecretScope = "environment"
)

// SecretKind categorizes the credential stored in the vault.
type SecretKind string

const (
	// SecretKindLLMAPIKey stores an external AI provider API key.
	SecretKindLLMAPIKey SecretKind = "llm_api_key" //nolint:gosec // G101: enum identifier for secret kind, not credential material
	// SecretKindGeneric stores a general-purpose workspace secret.
	SecretKindGeneric SecretKind = "generic"
)

// SecretSummary holds non-sensitive metadata safe to return over HTTP APIs.
type SecretSummary struct {
	ID          id.SecretID
	WorkspaceID id.WorkspaceID
	Scope       SecretScope
	OwnerUserID id.UserID
	Name        string
	Kind        SecretKind
	Description string
	Hint        string
	CreatedBy   id.UserID
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// SecretRecord includes the AEAD ciphertext stored in PostgreSQL; never serialize over HTTP.
type SecretRecord struct {
	SecretSummary
	Ciphertext string
}

// CreateSecretInput holds inputs for sealing a new secret in the vault.
type CreateSecretInput struct {
	ActorID     id.UserID
	WorkspaceID id.WorkspaceID
	Scope       SecretScope
	Kind        SecretKind
	Name        string
	Description string
	Value       string
	IPAddr      string
}

// CreateSecret seals plaintext under AES-256-GCM bound to workspace and secret IDs
// and persists only ciphertext and a masked display hint.
func (s *Service) CreateSecret(ctx context.Context, in CreateSecretInput) (SecretSummary, error) {
	if in.WorkspaceID.IsZero() {
		return SecretSummary{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return SecretSummary{}, err
	}

	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > maxSecretNameLen {
		return SecretSummary{}, apperr.InvalidArgument("INVALID_SECRET_NAME", "Secret name must be 1-80 characters.")
	}
	desc := strings.TrimSpace(in.Description)
	if len(desc) > maxSecretDescriptionLen {
		return SecretSummary{}, apperr.InvalidArgument("INVALID_SECRET_DESCRIPTION", "Secret description must be at most 500 characters.")
	}
	if in.Scope != SecretScopePersonal && in.Scope != SecretScopeWorkspace {
		return SecretSummary{}, apperr.InvalidArgument("INVALID_SECRET_SCOPE", "Unsupported secret scope.")
	}
	if !isValidSecretKind(in.Kind) {
		return SecretSummary{}, apperr.InvalidArgument("INVALID_SECRET_KIND", "Unsupported secret kind.")
	}
	if in.Value == "" || len(in.Value) > maxSecretValueLen {
		return SecretSummary{}, apperr.InvalidArgument("INVALID_SECRET_VALUE", "Secret value must be 1-8192 bytes.")
	}

	secretID := id.NewSecret()
	ciphertext, err := s.cipher.Encrypt(in.Value, secretAAD(in.WorkspaceID, secretID))
	if err != nil {
		return SecretSummary{}, fmt.Errorf("encrypt secret value: %w", err)
	}

	var ownerUserID id.UserID
	if in.Scope == SecretScopePersonal {
		ownerUserID = in.ActorID
	}

	var created SecretSummary
	err = s.store.InTx(ctx, func(tx Tx) error {
		rec, txErr := tx.CreateSecret(ctx, SecretRecord{
			SecretSummary: SecretSummary{
				ID:          secretID,
				WorkspaceID: in.WorkspaceID,
				Scope:       in.Scope,
				OwnerUserID: ownerUserID,
				Name:        name,
				Kind:        in.Kind,
				Description: desc,
				Hint:        maskSecretHint(in.Value),
				CreatedBy:   in.ActorID,
			},
			Ciphertext: ciphertext,
		})
		if txErr != nil {
			if errors.Is(txErr, ErrAlreadyExists) {
				return apperr.Conflict("SECRET_NAME_CONFLICT", "A secret with this name already exists in the selected scope.")
			}
			return fmt.Errorf("create secret: %w", txErr)
		}

		if txErr = s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: in.WorkspaceID,
			ActorID:     in.ActorID,
			Action:      "secret.create",
			TargetType:  "secret",
			TargetID:    rec.ID.String(),
			Result:      AuditResultSuccess,
			IPAddr:      in.IPAddr,
			Details: map[string]any{
				"scope": string(rec.Scope),
				"kind":  string(rec.Kind),
				"name":  rec.Name,
			},
		}); txErr != nil {
			return txErr
		}
		created = rec.SecretSummary
		return nil
	})
	if err != nil {
		return SecretSummary{}, err
	}
	return created, nil
}

// ListSecrets returns non-sensitive secret metadata visible to actorID in workspaceID.
// Personal secrets owned by other workspace members are strictly excluded.
func (s *Service) ListSecrets(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, kind SecretKind) ([]SecretSummary, error) {
	if workspaceID.IsZero() {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return nil, err
	}
	if kind != "" && !isValidSecretKind(kind) {
		return nil, apperr.InvalidArgument("INVALID_SECRET_KIND", "Unsupported secret kind filter.")
	}
	items, err := s.store.ListSecretsVisibleToUser(ctx, workspaceID, actorID, kind)
	if err != nil {
		return nil, fmt.Errorf("list secrets: %w", err)
	}
	return slices.DeleteFunc(items, func(i SecretSummary) bool {
		return (i.Scope == SecretScopeProject || i.Scope == SecretScopeEnvironment) && i.CreatedBy != actorID
	}), nil
}

// CanUseSecret verifies that secretID exists in workspaceID and is accessible to
// actorID (enforcing personal secret ownership) without exposing plaintext.
func (s *Service) CanUseSecret(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, secretID id.SecretID) error {
	_, err := s.loadAuthorizedSecret(ctx, actorID, workspaceID, secretID)
	return err
}

// ResolveSecretValue decrypts an authorized secret strictly for internal server-side
// callers (such as LLM or provider adapters). Never expose its output over HTTP or logs.
func (s *Service) ResolveSecretValue(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, secretID id.SecretID) (string, error) {
	rec, err := s.loadAuthorizedSecret(ctx, actorID, workspaceID, secretID)
	if err != nil {
		return "", err
	}
	plain, err := s.cipher.Decrypt(rec.Ciphertext, secretAAD(workspaceID, secretID))
	if err != nil {
		return "", fmt.Errorf("decrypt secret value: %w", err)
	}
	return plain, nil
}

// DeleteSecret removes an encrypted secret when no configured model references it.
func (s *Service) DeleteSecret(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, secretID id.SecretID, ipAddr string) error {
	if workspaceID.IsZero() || secretID.IsZero() {
		return apperr.InvalidArgument("INVALID_ID", "Workspace ID and secret ID are required.")
	}
	rec, err := s.loadAuthorizedSecret(ctx, actorID, workspaceID, secretID)
	if err != nil {
		return err
	}

	if rec.CreatedBy != actorID {
		return apperr.Forbidden("SECRET_OWNER_REQUIRED", "Only the creator can delete this secret.")
	}
	return s.store.InTx(ctx, func(tx Tx) error {
		deleted, txErr := tx.DeleteSecret(ctx, workspaceID, secretID)
		if txErr != nil {
			if errors.Is(txErr, ErrSecretInUse) {
				return apperr.Conflict("SECRET_IN_USE", "Secret is currently referenced by an AI model and cannot be deleted.")
			}
			return fmt.Errorf("delete secret: %w", txErr)
		}
		if !deleted {
			return apperr.NotFound("SECRET_NOT_FOUND", "Secret not found in this workspace.")
		}
		return s.recordAuditTx(ctx, tx, AuditEntry{
			WorkspaceID: workspaceID,
			ActorID:     actorID,
			Action:      "secret.delete",
			TargetType:  "secret",
			TargetID:    secretID.String(),
			Result:      AuditResultSuccess,
			IPAddr:      ipAddr,
			Details: map[string]any{
				"scope": string(rec.Scope),
				"kind":  string(rec.Kind),
				"name":  rec.Name,
			},
		})
	})
}

func (s *Service) loadAuthorizedSecret(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, secretID id.SecretID) (SecretRecord, error) {
	if workspaceID.IsZero() || secretID.IsZero() {
		return SecretRecord{}, apperr.InvalidArgument("INVALID_ID", "Workspace ID and secret ID are required.")
	}
	if err := s.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return SecretRecord{}, err
	}
	rec, err := s.store.GetSecret(ctx, workspaceID, secretID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return SecretRecord{}, apperr.NotFound("SECRET_NOT_FOUND", "Secret not found in this workspace.")
		}
		return SecretRecord{}, fmt.Errorf("load secret: %w", err)
	}
	// Older unbound project and environment records cannot imply workspace-wide permission.
	if (rec.Scope == SecretScopeProject || rec.Scope == SecretScopeEnvironment) && rec.CreatedBy != actorID {
		return SecretRecord{}, apperr.NotFound("SECRET_NOT_FOUND", "Secret not found in this workspace.")
	}
	if rec.Scope == SecretScopePersonal && rec.OwnerUserID != actorID {
		return SecretRecord{}, apperr.NotFound("SECRET_NOT_FOUND", "Secret not found in this workspace.")
	}
	return rec, nil
}

func secretAAD(workspaceID id.WorkspaceID, secretID id.SecretID) string {
	return workspaceID.String() + ":" + secretID.String() + ":secret"
}

func isValidSecretScope(s SecretScope) bool {
	switch s {
	case SecretScopePersonal, SecretScopeWorkspace, SecretScopeProject, SecretScopeEnvironment:
		return true
	default:
		return false
	}
}

func isValidSecretKind(k SecretKind) bool {
	switch k {
	case SecretKindLLMAPIKey, SecretKindGeneric:
		return true
	default:
		return false
	}
}

// maskSecretHint produces a short non-recoverable display hint (e.g. "sk-...8a2f")
// while revealing nothing useful for short secrets.
func maskSecretHint(raw string) string {
	n := len(raw)
	if n <= 8 {
		return "****"
	}
	return raw[:3] + "..." + raw[n-4:]
}
