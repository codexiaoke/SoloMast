// Package pgstore persists Git metadata without holding database locks over Git I/O.
package pgstore

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"solomast/internal/access"
	"solomast/internal/delivery"
	"solomast/internal/delivery/pgstore/dbgen"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

// AuditWriter appends to the access domain through a caller-owned transaction.
type AuditWriter func(context.Context, pgx.Tx, access.AuditEntry) error

// Store uses a single pool and binds audited writes to short transactions.
type Store struct {
	pool          *pgxpool.Pool
	q             *dbgen.Queries
	audit         AuditWriter
	enqueueBackup BackupEnqueuer
	enqueueOutbox func(context.Context, pgx.Tx, string, string) error
}

// New creates a Git store with an access-domain audit hook.
func New(pool *pgxpool.Pool, audit AuditWriter) *Store {
	return &Store{pool: pool, q: dbgen.New(pool), audit: audit}
}

func repoFromRow(row dbgen.DeliveryRepository) delivery.Repository {
	topics := row.Topics
	if topics == nil {
		topics = []string{}
	}
	return delivery.Repository{
		ID:                     row.ID,
		WorkspaceID:            row.WorkspaceID,
		OwnerID:                row.OwnerID,
		Name:                   row.Name,
		DefaultBranch:          row.DefaultBranch,
		Visibility:             row.Visibility,
		State:                  row.State,
		CreatedAt:              row.CreatedAt,
		Description:            row.Description,
		Homepage:               row.Homepage,
		Topics:                 topics,
		ArchivedAt:             row.ArchivedAt,
		DeletedAt:              row.DeletedAt,
		UpdatedAt:              row.UpdatedAt,
		InitReadme:             row.InitReadme,
		GitignoreTemplate:      row.GitignoreTemplate,
		LicenseTemplate:        row.LicenseTemplate,
		ForkParentWorkspaceID:  row.ForkParentWorkspaceID,
		ForkParentRepositoryID: row.ForkParentRepositoryID,
		ForkPrivateUpstream:    row.ForkPrivateUpstream,
		PolicyVersion:          row.PolicyVersion,
		AllowPrivateFork:       row.AllowPrivateFork,
		RestoreOperationID:     row.RestoreOperationID,
	}
}

func repository(row dbgen.DeliveryRepository, err error) (delivery.Repository, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return delivery.Repository{}, delivery.Missing()
	}
	return repoFromRow(row), err
}

// IsGitPrincipal checks active workspace membership even for repository owners.
func (s *Store) IsGitPrincipal(ctx context.Context, workspace, actor string) (bool, error) {
	return s.q.IsGitPrincipal(ctx, dbgen.IsGitPrincipalParams{WorkspaceID: workspace, UserID: actor})
}

// All two-repository mutations take the same ID order, independent of workspace and direction.
func lockRepositoryPair(ctx context.Context, q *dbgen.Queries, a, b delivery.Repository) (delivery.Repository, delivery.Repository, error) {
	first, second := &a, &b
	if first.ID > second.ID {
		first, second = second, first
	}
	for _, r := range []*delivery.Repository{first, second} {
		locked, err := repository(q.LockRepository(ctx, dbgen.LockRepositoryParams{WorkspaceID: r.WorkspaceID, ID: r.ID}))
		if err != nil {
			return delivery.Repository{}, delivery.Repository{}, err
		}
		*r = locked
	}
	return a, b, nil
}

// Writers that do not change repository metadata must still serialize with the restore fence.
func lockAgainstRestore(ctx context.Context, q *dbgen.Queries, r delivery.Repository) error {
	current, err := repository(q.LockRepository(ctx, dbgen.LockRepositoryParams{WorkspaceID: r.WorkspaceID, ID: r.ID}))
	if err != nil {
		return err
	}
	if current.RestoreOperationID != "" {
		return delivery.RepositoryRestoring()
	}
	return nil
}

// Lock the repository before reading grants. At READ COMMITTED a separate statement
// after the wait sees revocations committed by the previous lock holder.
func lockAuthorized(ctx context.Context, q *dbgen.Queries, expected delivery.Repository, actor string, restore bool, actions ...delivery.RepositoryAction) error {
	r, err := repository(q.LockRepository(ctx, dbgen.LockRepositoryParams{WorkspaceID: expected.WorkspaceID, ID: expected.ID}))
	if err != nil {
		return err
	}
	return authorizeLocked(ctx, q, r, expected, actor, restore, actions...)
}

func authorizeLocked(ctx context.Context, q *dbgen.Queries, r, expected delivery.Repository, actor string, restore bool, actions ...delivery.RepositoryAction) error {
	if r.RestoreOperationID != "" {
		return delivery.RepositoryRestoring()
	}
	if !r.UpdatedAt.Equal(expected.UpdatedAt) || r.OwnerID != expected.OwnerID || r.State != "ready" || (r.DeletedAt != nil) != restore {
		return apperr.Conflict("REPOSITORY_CHANGED", "Repository changed. Reload and retry.")
	}
	if restore {
		r.DeletedAt = nil
	}
	tx := &Store{q: q}
	active, err := tx.IsGitPrincipal(ctx, r.WorkspaceID, actor)
	if err != nil {
		return err
	}
	perms, err := delivery.RepositoryPermissions(ctx, tx, r, actor)
	if err != nil {
		return err
	}
	for _, action := range actions {
		if !active || !perms[delivery.ActionRead] || !perms[action] {
			return apperr.Forbidden("FORBIDDEN", "You do not have permission for this repository action.")
		}
	}
	if r.PolicyVersion != expected.PolicyVersion {
		return apperr.Conflict("POLICY_CHANGED", "Repository policy changed. Reload and retry.")
	}
	return nil
}

// ByID resolves a registration within its workspace.
func (s *Store) ByID(ctx context.Context, ws, repo string) (delivery.Repository, error) {
	return repository(s.q.RepositoryByID(ctx, dbgen.RepositoryByIDParams{WorkspaceID: ws, ID: repo}))
}

// ByName resolves a clone path, including its workspace.
func (s *Store) ByName(ctx context.Context, ws, name string) (delivery.Repository, error) {
	return repository(s.q.RepositoryByName(ctx, dbgen.RepositoryByNameParams{WorkspaceID: ws, Name: name}))
}

// Reserve claims the clone path in the same transaction as the registration.
func (s *Store) Reserve(ctx context.Context, r delivery.Repository) (delivery.Repository, error) {
	var row dbgen.DeliveryRepository
	err := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		n, err := q.Reserve(ctx, dbgen.ReserveParams{
			WorkspaceID: r.WorkspaceID, ID: r.ID, Name: r.Name, OwnerID: r.OwnerID, DefaultBranch: r.DefaultBranch,
			ForkParentWorkspaceID: r.ForkParentWorkspaceID, ForkParentRepositoryID: r.ForkParentRepositoryID, ForkPrivateUpstream: r.ForkPrivateUpstream,
			Description: r.Description, InitReadme: r.InitReadme, GitignoreTemplate: r.GitignoreTemplate, LicenseTemplate: r.LicenseTemplate,
		})
		if err != nil {
			return err
		}
		if n == 1 {
			if err := claimPath(ctx, q, r, r.Name); err != nil {
				return err
			}
		}
		row, err = q.RepositoryByName(ctx, dbgen.RepositoryByNameParams{WorkspaceID: r.WorkspaceID, Name: r.Name, IncludeProvisioning: true})
		if errors.Is(err, pgx.ErrNoRows) {
			return delivery.NameTaken()
		}
		return err
	})
	return repoFromRow(row), err
}

// List filters out inaccessible repositories before pagination.
func (s *Store) List(ctx context.Context, ws, user string, limit, offset int32, filter delivery.ListFilter) ([]delivery.Repository, error) {
	rows, err := s.q.VisibleRepositories(ctx, dbgen.VisibleRepositoriesParams{
		WorkspaceID: ws, ActorID: user, PageLimit: limit, PageOffset: offset,
		IncludeArchived: filter.IncludeArchived, IncludeDeleted: filter.IncludeDeleted,
	})
	if err != nil {
		return nil, err
	}
	out := make([]delivery.Repository, len(rows))
	for i, v := range rows {
		out[i] = repoFromRow(v)
	}
	return out, nil
}

// SetStar persists a user's star bookmark after rechecking repository read access.
func (s *Store) SetStar(ctx context.Context, r delivery.Repository, actor string, starred bool) (delivery.StarStatus, error) {
	var out delivery.StarStatus
	err := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		allowed, err := q.CanReadRepository(ctx, dbgen.CanReadRepositoryParams{
			WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ActorID: actor,
		})
		if err != nil {
			return err
		}
		if !allowed {
			return delivery.Missing()
		}
		if starred {
			if err := q.SetRepositoryStar(ctx, dbgen.SetRepositoryStarParams{
				WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, UserID: actor,
			}); err != nil {
				return err
			}
		} else {
			if err := q.DeleteRepositoryStar(ctx, dbgen.DeleteRepositoryStarParams{
				WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, UserID: actor,
			}); err != nil {
				return err
			}
		}
		count, err := q.CountRepositoryStars(ctx, dbgen.CountRepositoryStarsParams{
			WorkspaceID: r.WorkspaceID, RepositoryID: r.ID,
		})
		if err != nil {
			return err
		}
		out = delivery.StarStatus{Starred: starred, StarCount: count}
		return nil
	})
	return out, err
}

// RepositorySocial loads star and visible fork counts in one query without touching git-daemon roles.
func (s *Store) RepositorySocial(ctx context.Context, workspace, actor string, repoIDs []string) (map[string]delivery.RepositorySocial, error) {
	if len(repoIDs) == 0 {
		return map[string]delivery.RepositorySocial{}, nil
	}
	rows, err := s.q.RepositorySocialCounts(ctx, dbgen.RepositorySocialCountsParams{
		WorkspaceID:   workspace,
		ActorID:       actor,
		RepositoryIds: repoIDs,
	})
	if err != nil {
		return nil, err
	}
	out := make(map[string]delivery.RepositorySocial, len(rows))
	for _, row := range rows {
		out[row.RepositoryID] = delivery.RepositorySocial{
			StarCount: row.StarCount,
			ForkCount: row.ForkCount,
			Starred:   row.Starred,
		}
	}
	return out, nil
}

func (s *Store) mutate(ctx context.Context, r delivery.Repository, actor, op, action string, info map[string]any, fn func(*dbgen.Queries) (int64, error), events ...*delivery.WebhookEvent) error {
	return pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		entry := access.AuditEntry{
			WorkspaceID: id.WorkspaceID(r.WorkspaceID),
			ActorID:     id.UserID(actor),
			OperationID: id.OperationID(op),
			Action:      action,
			TargetType:  "repository",
			TargetID:    r.ID,
			Result:      "success",
			Details:     info,
		}
		n, err := fn(s.q.WithTx(tx))
		if errors.Is(err, pgx.ErrNoRows) {
			return delivery.Missing()
		}
		if err != nil || n == 0 {
			return err
		}
		for _, event := range events {
			if event.ID != "" {
				if err := s.enqueueWebhookOutboxTx(ctx, tx, r, *event); err != nil {
					return err
				}
			}
		}
		if action == "git.delete" {
			// A later undelete must not reactivate an old administrator's timer.
			if err := s.q.WithTx(tx).DisableBackupSchedule(ctx, dbgen.DisableBackupScheduleParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID}); err != nil {
				return err
			}
		}
		if action == "git.archive" || action == "git.unarchive" {
			request := entry
			request.ID = id.NewAudit()
			request.Action += ".requested"
			if err := s.audit(ctx, tx, request); err != nil {
				return err
			}
		}
		entry.ID = id.NewAudit()
		return s.audit(ctx, tx, entry)
	})
}

// Publish makes a prepared directory reachable only after its audit is durable.
func (s *Store) Publish(ctx context.Context, r delivery.Repository, actor string) error {
	action := "git.create"
	var details map[string]any
	if r.ForkParentRepositoryID != nil {
		action = "git.fork.create"
		details = map[string]any{"parentRepositoryId": *r.ForkParentRepositoryID, "parentWorkspaceId": *r.ForkParentWorkspaceID}
	}
	return s.mutate(ctx, r, actor, id.NewOperation().String(), action, details, func(q *dbgen.Queries) (int64, error) {
		if r.ForkParentRepositoryID != nil {
			// A long copy can outlive the upstream opt-in. Ordinary restore uses its own transaction.
			parent, fork, err := lockRepositoryPair(ctx, q, delivery.Repository{WorkspaceID: *r.ForkParentWorkspaceID, ID: *r.ForkParentRepositoryID}, r)
			if err != nil {
				return 0, err
			}
			if !fork.ForkOf(parent) || parent.Visibility != "public" && !fork.ForkPrivateUpstream {
				return 0, delivery.Missing()
			}
			if err = parent.CheckForkPermission(); err != nil {
				return 0, err
			}
		}
		return q.Publish(ctx, dbgen.PublishParams{WorkspaceID: r.WorkspaceID, ID: r.ID, OwnerID: actor})
	})
}

// Issue stores only the digest or public key fingerprint.
func (s *Store) Issue(ctx context.Context, r delivery.Repository, actor string, c delivery.Credential) error {
	return s.mutate(ctx, r, actor, id.NewOperation().String(), "git.credential.issue", map[string]any{"credentialId": c.ID, "kind": c.Kind, "writable": c.Writable}, func(q *dbgen.Queries) (int64, error) {
		if err := lockAgainstRestore(ctx, q, r); err != nil {
			return 0, err
		}
		_, err := q.InsertCredential(ctx, dbgen.InsertCredentialParams{
			ID:           c.ID,
			WorkspaceID:  r.WorkspaceID,
			RepositoryID: r.ID,
			UserID:       actor,
			Kind:         c.Kind,
			Fingerprint:  c.Fingerprint,
			Writable:     c.Writable,
			ExpiresAt:    c.ExpiresAt,
			UpdatedAt:    r.UpdatedAt,
		})
		if pg, ok := errors.AsType[*pgconn.PgError](err); ok && pg.Code == "23505" && pg.ConstraintName == "repository_credentials_unique_ssh" {
			return 0, apperr.Conflict("SSH_KEY_ALREADY_REGISTERED", "This SSH public key is already registered for this repository.")
		}
		return 1, err
	})
}

// Credentials lists non-revoked credentials for the selected repository.
func (s *Store) Credentials(ctx context.Context, r delivery.Repository, actor string, admin bool) ([]delivery.Credential, error) {
	rows, err := s.q.Credentials(ctx, dbgen.CredentialsParams{ActorID: actor, IsAdmin: admin, WorkspaceID: r.WorkspaceID, RepositoryID: r.ID})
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
func (s *Store) Revoke(ctx context.Context, r delivery.Repository, actor string, admin bool, credential string) error {
	return s.mutate(ctx, r, actor, id.NewOperation().String(), "git.credential.revoke", map[string]any{"credentialId": credential}, func(q *dbgen.Queries) (int64, error) {
		out, err := q.RevokeCredential(ctx, dbgen.RevokeCredentialParams{ActorID: actor, IsAdmin: admin, WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: credential})
		if err != nil {
			return 0, err
		}
		if out.Denied {
			return 0, apperr.Forbidden("GIT_PERMISSION_DENIED", "Only an administrator can revoke another member's credential.")
		}
		if !out.Changed {
			return 0, nil
		}
		return 1, nil
	})
}

// Authorize intersects the current grant union with a live credential at each transport check.
func (s *Store) Authorize(ctx context.Context, r delivery.Repository, kind, fp string, writing bool) (delivery.AuthorizedCredential, error) {
	credential, err := s.q.Authorize(ctx, dbgen.AuthorizeParams{
		WorkspaceID:    r.WorkspaceID,
		RepositoryID:   r.ID,
		Kind:           kind,
		Fingerprint:    fp,
		Writing:        writing,
		RepositoryName: r.Name,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return delivery.AuthorizedCredential{}, nil
	}
	if err != nil {
		return delivery.AuthorizedCredential{}, err
	}
	// A hook may receive a snapshot from before a change to the default branch.
	if writing && r.DefaultBranch != credential.DefaultBranch {
		return delivery.AuthorizedCredential{}, nil
	}
	r.OwnerID, r.ArchivedAt = credential.OwnerID, credential.ArchivedAt
	perms, err := delivery.RepositoryPermissions(ctx, s, r, credential.UserID)
	if err != nil {
		return delivery.AuthorizedCredential{}, err
	}
	perms = delivery.IntersectCredential(perms, credential.Writable)
	if !perms[delivery.ActionRead] || writing && !perms[delivery.ActionWrite] {
		return delivery.AuthorizedCredential{}, nil
	}
	if writing && credential.PullMirror {
		return delivery.AuthorizedCredential{}, delivery.PullMirrorReadOnly()
	}
	return delivery.AuthorizedCredential{ID: credential.ID, UserID: credential.UserID}, nil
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
		n, e := q.FinishPush(ctx, dbgen.FinishPushParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID, ID: p.ID, ActorID: p.ActorID, Applied: changes})
		if e == nil && n == 1 && len(applied) > 0 {
			// Hosting has no River client or subscription access. The panel periodically claims these events.
			refs := make([]map[string]string, len(applied))
			for i, c := range applied {
				refs[i] = map[string]string{"ref": c.Ref, "oldOid": c.Old, "newOid": c.New}
			}
			_, e = insertOutbox(ctx, q, r, delivery.WebhookEvent{ID: p.ID, Type: "push", RepositoryID: r.ID, Action: "git.push", Data: map[string]any{"protocol": p.Protocol, "changes": refs}})
		}
		return n, e
	})
}
