package pgstore

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"solomast/internal/access"
	"solomast/internal/access/pgstore/dbgen"
	"solomast/internal/platform/id"
)

const pgForeignKeyViolationCode = "23503"

func (s *txStore) CreateSecret(ctx context.Context, secret access.SecretRecord) (access.SecretRecord, error) {
	row, err := s.q.CreateSecret(ctx, dbgen.CreateSecretParams{
		WorkspaceID: secret.WorkspaceID.String(),
		ID:          secret.ID.String(),
		Scope:       string(secret.Scope),
		OwnerUserID: optUserID(secret.OwnerUserID),
		Name:        secret.Name,
		Kind:        string(secret.Kind),
		Description: secret.Description,
		Ciphertext:  secret.Ciphertext,
		Hint:        secret.Hint,
		CreatedBy:   secret.CreatedBy.String(),
	})
	if err != nil {
		if isUniqueViolation(err) {
			return access.SecretRecord{}, access.ErrAlreadyExists
		}
		return access.SecretRecord{}, err
	}
	return toSecretRecord(row), nil
}

func (s *txStore) GetSecret(ctx context.Context, workspaceID id.WorkspaceID, secretID id.SecretID) (access.SecretRecord, error) {
	row, err := s.q.GetSecret(ctx, dbgen.GetSecretParams{
		WorkspaceID: workspaceID.String(),
		ID:          secretID.String(),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return access.SecretRecord{}, access.ErrNotFound
		}
		return access.SecretRecord{}, err
	}
	return toSecretRecord(row), nil
}

func (s *txStore) ListSecretsVisibleToUser(ctx context.Context, workspaceID id.WorkspaceID, userID id.UserID, kind access.SecretKind) ([]access.SecretSummary, error) {
	var kindPtr *string
	if kind != "" {
		k := string(kind)
		kindPtr = &k
	}
	uid := userID.String()
	rows, err := s.q.ListSecretsVisibleToUser(ctx, dbgen.ListSecretsVisibleToUserParams{
		WorkspaceID: workspaceID.String(),
		OwnerUserID: &uid,
		Kind:        kindPtr,
	})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	out := make([]access.SecretSummary, 0, len(rows))
	for _, row := range rows {
		var ownerID id.UserID
		if row.OwnerUserID != nil {
			ownerID = id.UserID(*row.OwnerUserID)
		}
		out = append(out, access.SecretSummary{
			ID:          id.SecretID(row.ID),
			WorkspaceID: id.WorkspaceID(row.WorkspaceID),
			Scope:       access.SecretScope(row.Scope),
			OwnerUserID: ownerID,
			Name:        row.Name,
			Kind:        access.SecretKind(row.Kind),
			Description: row.Description,
			Hint:        row.Hint,
			CreatedBy:   id.UserID(row.CreatedBy),
			CreatedAt:   row.CreatedAt,
			UpdatedAt:   row.UpdatedAt,
		})
	}
	return out, nil
}

func (s *txStore) DeleteSecret(ctx context.Context, workspaceID id.WorkspaceID, secretID id.SecretID) (bool, error) {
	n, err := s.q.DeleteSecret(ctx, dbgen.DeleteSecretParams{
		WorkspaceID: workspaceID.String(),
		ID:          secretID.String(),
	})
	if err != nil {
		if isForeignKeyViolation(err) {
			return false, access.ErrSecretInUse
		}
		return false, err
	}
	return n > 0, nil
}

func toSecretRecord(row dbgen.AccessSecret) access.SecretRecord {
	var ownerID id.UserID
	if row.OwnerUserID != nil {
		ownerID = id.UserID(*row.OwnerUserID)
	}
	return access.SecretRecord{
		SecretSummary: access.SecretSummary{
			ID:          id.SecretID(row.ID),
			WorkspaceID: id.WorkspaceID(row.WorkspaceID),
			Scope:       access.SecretScope(row.Scope),
			OwnerUserID: ownerID,
			Name:        row.Name,
			Kind:        access.SecretKind(row.Kind),
			Description: row.Description,
			Hint:        row.Hint,
			CreatedBy:   id.UserID(row.CreatedBy),
			CreatedAt:   row.CreatedAt,
			UpdatedAt:   row.UpdatedAt,
		},
		Ciphertext: row.Ciphertext,
	}
}

func isForeignKeyViolation(err error) bool {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		return pgErr.Code == pgForeignKeyViolationCode
	}
	return false
}
