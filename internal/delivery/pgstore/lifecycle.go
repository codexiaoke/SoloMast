package pgstore

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"solomast/internal/delivery"
	"solomast/internal/delivery/pgstore/dbgen"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

func claimPath(ctx context.Context, q *dbgen.Queries, r delivery.Repository, name string) error {
	n, err := q.ClaimPath(ctx, dbgen.ClaimPathParams{WorkspaceID: r.WorkspaceID, Name: name, RepositoryID: r.ID})
	if err == nil && n != 1 {
		return delivery.NameTaken()
	}
	return err
}

func retirePath(ctx context.Context, q *dbgen.Queries, r delivery.Repository) error {
	n, err := q.RetirePath(ctx, dbgen.RetirePathParams{WorkspaceID: r.WorkspaceID, Name: r.Name, RepositoryID: r.ID})
	if err == nil && n != 1 {
		return errors.New("missing active repository path")
	}
	return err
}

// Every lifecycle write checks the snapshot the actor confirmed, then holds the
// repository row before touching paths or credentials in that same transaction.
func (s *Store) change(ctx context.Context, r delivery.Repository, actor, action string, info map[string]any, actions []delivery.RepositoryAction, apply func(*dbgen.Queries) (dbgen.DeliveryRepository, error)) (delivery.Repository, error) {
	var row dbgen.DeliveryRepository
	err := s.mutate(ctx, r, actor, id.NewOperation().String(), action, info, func(q *dbgen.Queries) (int64, error) {
		if len(actions) == 0 {
			actions = []delivery.RepositoryAction{delivery.ActionAdmin}
		}
		if err := lockAuthorized(ctx, q, r, actor, action == "git.restore", actions...); err != nil {
			return 0, err
		}
		var err error
		row, err = apply(q)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, apperr.Conflict("REPOSITORY_CHANGED", "Repository changed. Reload and retry.")
		}
		if pg, ok := errors.AsType[*pgconn.PgError](err); ok && pg.Code == "23505" && pg.ConstraintName == "repositories_workspace_id_name_key" {
			return 0, delivery.NameTaken()
		}
		return 1, err
	})
	if err != nil {
		return delivery.Repository{}, err
	}
	return repoFromRow(row), nil
}

// Restoring a repository or re-enabling a subscription must not replay old outbound work.
func disableOutbound(ctx context.Context, q *dbgen.Queries, r delivery.Repository) error {
	if err := q.DisableWebhooks(ctx, dbgen.DisableWebhooksParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID}); err != nil {
		return err
	}
	return q.DisablePushMirrors(ctx, dbgen.DisablePushMirrorsParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID})
}

// Edit switches metadata and the active path together, keeping retired names reserved.
func (s *Store) Edit(ctx context.Context, r delivery.Repository, actor string, next delivery.Metadata) (delivery.Repository, error) {
	action := "git.edit"
	if r.Name != next.Name {
		action = "git.rename"
	} else if r.Visibility != next.Visibility {
		action = "git.visibility"
	}
	info := map[string]any{
		"oldName": r.Name, "name": next.Name, "oldVisibility": r.Visibility, "visibility": next.Visibility,
		"allowPrivateFork": next.AllowPrivateFork, "descriptionChanged": r.Description != next.Description,
		"homepageChanged": r.Homepage != next.Homepage,
	}
	var required []delivery.RepositoryAction
	if next.EditVisibility || next.Visibility != r.Visibility {
		required = append(required, delivery.ActionPublish)
	}
	if next.EditDetails || next.AllowPrivateFork != r.AllowPrivateFork || next.Name != r.Name || next.Description != r.Description || next.Homepage != r.Homepage {
		required = append(required, delivery.ActionAdmin)
	}
	topics := next.Topics
	if topics == nil {
		topics = []string{}
	}
	return s.change(ctx, r, actor, action, info, required, func(q *dbgen.Queries) (dbgen.DeliveryRepository, error) {
		row, err := q.EditRepository(ctx, dbgen.EditRepositoryParams{
			ID: r.ID, WorkspaceID: r.WorkspaceID, OwnerID: r.OwnerID, ActorID: actor, UpdatedAt: r.UpdatedAt,
			Name: next.Name, Description: next.Description, Homepage: next.Homepage, Topics: topics,
			Visibility: next.Visibility, AllowPrivateFork: next.AllowPrivateFork,
		})
		if err == nil && r.Visibility == "public" && next.Visibility == "private" {
			err = disableOutbound(ctx, q, r)
		}
		if err != nil || next.Name == r.Name {
			return row, err
		}
		if err = retirePath(ctx, q, r); err != nil {
			return row, err
		}
		return row, claimPath(ctx, q, r, next.Name)
	})
}

// SetDefaultBranch records the verified HEAD and its audit while the host still owns the writer lease.
func (s *Store) SetDefaultBranch(ctx context.Context, r delivery.Repository, actor, branch string) error {
	info := map[string]any{"oldBranch": r.DefaultBranch, "defaultBranch": branch}
	_, err := s.change(ctx, r, actor, "git.default_branch", info, nil, func(q *dbgen.Queries) (dbgen.DeliveryRepository, error) {
		return q.SetDefaultBranch(ctx, dbgen.SetDefaultBranchParams{
			ID: r.ID, WorkspaceID: r.WorkspaceID, OwnerID: r.OwnerID, ActorID: actor, UpdatedAt: r.UpdatedAt, DefaultBranch: branch,
		})
	})
	return err
}

// SetArchived records both sides of a write-policy transition.
func (s *Store) SetArchived(ctx context.Context, r delivery.Repository, actor string, archive bool) (delivery.Repository, error) {
	action := "git.unarchive"
	if archive {
		action = "git.archive"
	}
	info := map[string]any{"wasArchived": r.ArchivedAt != nil, "archived": archive}
	return s.change(ctx, r, actor, action, info, nil, func(q *dbgen.Queries) (dbgen.DeliveryRepository, error) {
		return q.SetArchived(ctx, dbgen.SetArchivedParams{
			ID: r.ID, WorkspaceID: r.WorkspaceID, OwnerID: r.OwnerID, ActorID: actor, UpdatedAt: r.UpdatedAt, Archive: archive,
		})
	})
}

// ActiveCredentialCount excludes expired registrations from the deletion preview.
func (s *Store) ActiveCredentialCount(ctx context.Context, r delivery.Repository) (int64, error) {
	return s.q.ActiveCredentialCount(ctx, dbgen.ActiveCredentialCountParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID})
}

// Delete retires the clone address and invalidates even expired credentials.
func (s *Store) Delete(ctx context.Context, r delivery.Repository, actor string) error {
	info := map[string]any{"name": r.Name, "visibility": r.Visibility}
	_, err := s.change(ctx, r, actor, "git.delete", info, nil, func(q *dbgen.Queries) (dbgen.DeliveryRepository, error) {
		row, err := q.DeleteRepository(ctx, dbgen.DeleteRepositoryParams{
			ID: r.ID, WorkspaceID: r.WorkspaceID, OwnerID: r.OwnerID, ActorID: actor, Name: r.Name, UpdatedAt: r.UpdatedAt,
		})
		if err != nil {
			return row, err
		}
		if err = retirePath(ctx, q, r); err != nil {
			return row, err
		}
		if err = disableOutbound(ctx, q, r); err != nil {
			return row, err
		}
		info["revokedCredentials"], err = q.RevokeAll(ctx, dbgen.RevokeAllParams{WorkspaceID: r.WorkspaceID, RepositoryID: r.ID})
		return row, err
	})
	return err
}

// Restore can only reactivate the path held at deletion or claim a never-used name.
func (s *Store) Restore(ctx context.Context, r delivery.Repository, actor, name string) (delivery.Repository, error) {
	info := map[string]any{"oldName": r.Name, "name": name, "visibility": "private"}
	return s.change(ctx, r, actor, "git.restore", info, nil, func(q *dbgen.Queries) (dbgen.DeliveryRepository, error) {
		row, err := q.RestoreRepository(ctx, dbgen.RestoreRepositoryParams{
			ID: r.ID, WorkspaceID: r.WorkspaceID, OwnerID: r.OwnerID, ActorID: actor, UpdatedAt: r.UpdatedAt, Name: name,
		})
		if err != nil {
			return row, err
		}
		if name != r.Name {
			return row, claimPath(ctx, q, r, name)
		}
		n, err := q.RestorePath(ctx, dbgen.RestorePathParams{WorkspaceID: r.WorkspaceID, Name: name, RepositoryID: r.ID})
		if err == nil && n != 1 {
			return row, delivery.NameTaken()
		}
		return row, err
	})
}
