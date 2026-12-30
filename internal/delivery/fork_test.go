package delivery_test

import (
	"context"
	"errors"
	"testing"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
)

type forkGrantReader struct {
	delivery.GrantReader
	workspace, repo, actor string
	allowed                bool
	err                    error
}

func (r *forkGrantReader) CanReadRepository(_ context.Context, ws, repo, actor string) (bool, error) {
	r.workspace, r.repo, r.actor = ws, repo, actor
	return r.allowed, r.err
}

func TestForkOwnerNeedsLiveUpstreamRead(t *testing.T) {
	t.Parallel()
	parent := delivery.Repository{ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String()}
	fork := delivery.Repository{ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String(), OwnerID: id.NewUser().String(),
		ForkParentWorkspaceID: &parent.WorkspaceID, ForkParentRepositoryID: &parent.ID, ForkPrivateUpstream: true}
	reader := &forkGrantReader{allowed: true}
	perms, err := delivery.RepositoryPermissions(t.Context(), reader, fork, fork.OwnerID)
	if err != nil || !perms[delivery.ActionWrite] || reader.workspace != parent.WorkspaceID || reader.repo != parent.ID || reader.actor != fork.OwnerID {
		t.Fatalf("wrong parent authority: %v %v %+v", perms, err, reader)
	}
	reader.allowed = false
	for _, failure := range []error{nil, errors.New("unavailable")} {
		reader.err = failure
		perms, err = delivery.RepositoryPermissions(t.Context(), reader, fork, fork.OwnerID)
		if !errors.Is(err, failure) || len(perms) > 0 {
			t.Fatalf("unexpected owner rights: %v %v", perms, err)
		}
	}
	fork.ForkPrivateUpstream = false
	perms, err = delivery.RepositoryPermissions(t.Context(), reader, fork, fork.OwnerID)
	if err != nil || !perms[delivery.ActionWrite] {
		t.Fatalf("public origin: %v %v", perms, err)
	}
}
