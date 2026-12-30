package pgstore

import (
	"context"

	"solomast/internal/delivery"
	"solomast/internal/delivery/pgstore/dbgen"
)

// CanReadRepository follows private ancestors in a single statement, even for transport credentials.
func (s *Store) CanReadRepository(ctx context.Context, workspace, repo, actor string) (bool, error) {
	return s.q.CanReadRepository(ctx, dbgen.CanReadRepositoryParams{WorkspaceID: workspace, RepositoryID: repo, ActorID: actor})
}

// ListForks filters both workspace and repository access before applying pagination.
func (s *Store) ListForks(ctx context.Context, parent delivery.Repository, actor string, limit, offset int32) ([]delivery.Repository, error) {
	rows, err := s.q.ListForks(ctx, dbgen.ListForksParams{
		ForkParentWorkspaceID: &parent.WorkspaceID, ForkParentRepositoryID: &parent.ID,
		ActorID: actor, PageLimit: limit, PageOffset: offset,
	})
	if err != nil {
		return nil, err
	}
	out := make([]delivery.Repository, len(rows))
	for i, row := range rows {
		out[i] = delivery.Repository(row)
	}
	return out, nil
}
