// Package pgstore persists Git metadata without holding database locks over Git I/O.
package pgstore

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/access"
	"solomast/internal/delivery"
	"solomast/internal/delivery/pgstore/dbgen"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

// AuditWriter appends to the access domain through a caller-owned transaction.
type AuditWriter func(context.Context, pgx.Tx, access.AuditEntry) error

// Store uses a single pool and binds audited writes to short transactions.
type Store struct {
	pool  *pgxpool.Pool
	q     *dbgen.Queries
	audit AuditWriter
}

// New creates a Git store with an access-domain audit hook.
func New(pool *pgxpool.Pool, audit AuditWriter) *Store { return &Store{pool, dbgen.New(pool), audit} }

func repository(row dbgen.DeliveryRepository, err error) (delivery.Repository, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return delivery.Repository{}, delivery.Missing()
	}
	return delivery.Repository(row), err
}

// ByID resolves a registration within its workspace.
func (s *Store) ByID(ctx context.Context, ws, repo string) (delivery.Repository, error) {
	return repository(s.q.RepositoryByID(ctx, dbgen.RepositoryByIDParams{WorkspaceID: ws, ID: repo}))
}

// ByName resolves a clone path, including its workspace.
func (s *Store) ByName(ctx context.Context, ws, name string) (delivery.Repository, error) {
	return repository(s.q.RepositoryByName(ctx, dbgen.RepositoryByNameParams{WorkspaceID: ws, Name: name}))
}

// Reserve is idempotent by workspace and immutable clone name.
func (s *Store) Reserve(ctx context.Context, r delivery.Repository) (delivery.Repository, error) {
	_, err := s.q.Reserve(ctx, dbgen.ReserveParams{
		WorkspaceID:   r.WorkspaceID,
		ID:            r.ID,
		Name:          r.Name,
		OwnerID:       r.OwnerID,
		DefaultBranch: r.DefaultBranch,
	})
	if err != nil {
		return delivery.Repository{}, err
	}
	return s.ByName(ctx, r.WorkspaceID, r.Name)
}

// List filters out other owners before pagination.
func (s *Store) List(ctx context.Context, ws, user string, limit, offset int32) ([]delivery.Repository, error) {
	rows, err := s.q.OwnedRepositories(ctx, dbgen.OwnedRepositoriesParams{WorkspaceID: ws, OwnerID: user, Limit: limit, Offset: offset})
	if err != nil {
		return nil, err
	}
	out := make([]delivery.Repository, len(rows))
	for i, v := range rows {
		out[i] = delivery.Repository(v)
	}
	return out, nil
}

func (s *Store) mutate(ctx context.Context, r delivery.Repository, actor, op, action string, info map[string]any, fn func(*dbgen.Queries) (int64, error)) error {
	return pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		n, err := fn(s.q.WithTx(tx))
		if errors.Is(err, pgx.ErrNoRows) {
			return delivery.Missing()
		}
		if err != nil || n == 0 {
			return err
		}
		return s.audit(ctx, tx, access.AuditEntry{
			ID:          id.NewAudit(),
			WorkspaceID: id.WorkspaceID(r.WorkspaceID),
			ActorID:     id.UserID(actor),
			OperationID: id.OperationID(op),
			Action:      action,
			TargetType:  "repository",
			TargetID:    r.ID,
			Result:      "success",
			Details:     info,
		})
	})
}

// Publish makes a prepared directory reachable only after its audit is durable.
func (s *Store) Publish(ctx context.Context, r delivery.Repository) error {
	return s.mutate(ctx, r, r.OwnerID, id.NewOperation().String(), "git.create", nil, func(q *dbgen.Queries) (int64, error) {
		return q.Publish(ctx, dbgen.PublishParams{WorkspaceID: r.WorkspaceID, ID: r.ID, OwnerID: r.OwnerID})
	})
}

// SetVisibility commits the policy change and audit together.
func (s *Store) SetVisibility(ctx context.Context, r delivery.Repository, v string) (delivery.Repository, error) {
	var row dbgen.DeliveryRepository
	err := s.mutate(ctx, r, r.OwnerID, id.NewOperation().String(), "git.visibility", map[string]any{"visibility": v}, func(q *dbgen.Queries) (int64, error) {
		var e error
		row, e = q.SetVisibility(ctx, dbgen.SetVisibilityParams{WorkspaceID: r.WorkspaceID, ID: r.ID, OwnerID: r.OwnerID, Visibility: v})
		return 1, e
	})
	return delivery.Repository(row), err
}

// Issue stores only the digest or public key fingerprint.
func (s *Store) Issue(ctx context.Context, r delivery.Repository, c delivery.Credential) error {
	return s.mutate(ctx, r, r.OwnerID, id.NewOperation().String(), "git.credential.issue", map[string]any{"credentialId": c.ID, "kind": c.Kind, "writable": c.Writable}, func(q *dbgen.Queries) (int64, error) {
		_, err := q.InsertCredential(ctx, dbgen.InsertCredentialParams{
			ID:           c.ID,
			WorkspaceID:  r.WorkspaceID,
			RepositoryID: r.ID,
			UserID:       r.OwnerID,
			Kind:         c.Kind,
			Fingerprint:  c.Fingerprint,
			Writable:     c.Writable,
			ExpiresAt:    c.ExpiresAt,
		})
		return 1, err
	})
}

// Credentials lists non-revoked credentials for the selected repository.
func (s *Store) Credentials(ctx context.Context, r delivery.Repository) ([]delivery.Credential, error) {
	rows, err := s.q.Credentials(ctx, dbgen.CredentialsParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID})
	if err != nil {
		return nil, err
	}
	out := make([]delivery.Credential, len(rows))
	for i, c := range rows {
		out[i] = delivery.Credential{ID: c.ID, Kind: c.Kind, Writable: c.Writable, ExpiresAt: c.ExpiresAt, Fingerprint: c.Fingerprint}
	}
	return out, nil
}

// Revoke is safe to repeat after a lost acknowledgement.
func (s *Store) Revoke(ctx context.Context, r delivery.Repository, credential string) error {
	return s.mutate(ctx, r, r.OwnerID, id.NewOperation().String(), "git.credential.revoke", map[string]any{"credentialId": credential}, func(q *dbgen.Queries) (int64, error) {
		return q.RevokeCredential(ctx, dbgen.RevokeCredentialParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: credential})
	})
}

// Authorize rechecks membership, account state, scope, expiry and revocation in one statement.
func (s *Store) Authorize(ctx context.Context, r delivery.Repository, kind, fp string, writing bool) (delivery.AuthorizedCredential, error) {
	credential, err := s.q.Authorize(ctx, dbgen.AuthorizeParams{
		WorkspaceID:  r.WorkspaceID,
		RepositoryID: r.ID,
		Kind:         kind,
		Fingerprint:  fp,
		Writing:      writing,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return delivery.AuthorizedCredential{}, nil
	}
	return delivery.AuthorizedCredential(credential), err
}

// BeginPush durably records the intended updates before Git can write refs.
func (s *Store) BeginPush(ctx context.Context, r delivery.Repository, p delivery.Push) error {
	changes, err := json.Marshal(p.Changes)
	if err != nil {
		return err
	}
	return s.q.BeginPush(ctx, dbgen.BeginPushParams{
		ID:           p.ID,
		WorkspaceID:  r.WorkspaceID,
		RepositoryID: r.ID,
		CredentialID: p.CredentialID,
		ActorID:      p.ActorID,
		Protocol:     p.Protocol,
		Changes:      changes,
	})
}

// PendingPush finds an unacknowledged operation before admitting a new writer.
func (s *Store) PendingPush(ctx context.Context, r delivery.Repository) (delivery.Push, error) {
	row, err := s.q.PendingPush(ctx, dbgen.PendingPushParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return delivery.Push{}, nil
	}
	if err != nil {
		return delivery.Push{}, err
	}
	p := delivery.Push{ID: row.ID, CredentialID: row.CredentialID, ActorID: row.ActorID, Protocol: row.Protocol}
	err = json.Unmarshal(row.Changes, &p.Changes)
	return p, err
}

// FinishPush records only verified changes and seals the corresponding audit entry.
func (s *Store) FinishPush(ctx context.Context, r delivery.Repository, p delivery.Push, applied []delivery.Change) error {
	changes, err := json.Marshal(applied)
	if err != nil {
		return err
	}
	action := "git.push"
	if len(applied) == 0 {
		action = "git.push.not_applied"
	}
	// Recovery can run under a different session after the original actor has lost access.
	return s.mutate(ctx, r, p.ActorID, p.ID, action, map[string]any{"credentialId": p.CredentialID, "protocol": p.Protocol, "changes": applied}, func(q *dbgen.Queries) (int64, error) {
		return q.FinishPush(ctx, dbgen.FinishPushParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: p.ID, ActorID: p.ActorID, Applied: changes})
	})
}
