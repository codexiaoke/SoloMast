package delivery_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/access"
	"solomast/internal/delivery"
	"solomast/internal/platform/id"
	"solomast/internal/system"
)

type importStub struct {
	repositoryStub
	delivery.ImportHosting
	delivery.ImportStore
	delivery.ImportTasks
	row                                delivery.RepositoryImport
	probe                              delivery.RemoteProbeResult
	checked, resolved, called, cleaned int
	secret                             id.SecretID
	revoked                            bool
}

func (s *importStub) ListSecrets(_ context.Context, actor id.UserID, ws id.WorkspaceID, _ access.SecretKind) ([]access.SecretSummary, error) {
	return []access.SecretSummary{{ID: s.secret, WorkspaceID: ws, OwnerUserID: actor, Kind: access.SecretKindGeneric, Scope: access.SecretScopePersonal}}, nil
}

func (s *importStub) CanUseSecret(_ context.Context, _ id.UserID, _ id.WorkspaceID, key id.SecretID) error {
	s.secret = key
	s.checked++
	if s.revoked {
		return errors.New("revoked")
	}
	return nil
}

func (s *importStub) ResolveSecretValue(context.Context, id.UserID, id.WorkspaceID, id.SecretID) (string, error) {
	s.resolved++
	return "test-private-value", nil
}

func (s *importStub) ProbeRemote(_ context.Context, l delivery.RemoteLocator, a delivery.RemoteAuth) (delivery.RemoteProbeResult, error) {
	s.called++
	if l.Scheme == "ssh" && (string(a.SSHPrivateKey) != "test-private-value" || a.HostKeyFingerprint == "" || a.Token != "") {
		return delivery.RemoteProbeResult{}, errors.New("incorrect SSH material")
	}
	s.probe.Locator = l
	return s.probe, s.hostErr
}

func (s *importStub) GetImport(context.Context, delivery.Scope, string) (delivery.RepositoryImport, error) {
	return s.row, nil
}
func (s *importStub) FinishImport(_ context.Context, i delivery.RepositoryImport) (delivery.RepositoryImport, error) {
	s.row = i
	return i, nil
}
func (s *importStub) CleanupStaging(context.Context, string) error { s.cleaned++; return nil }
func (s *importStub) UpdateTaskProgress(context.Context, id.WorkspaceID, id.TaskID, string, *int16) (system.BackgroundTask, error) {
	return system.BackgroundTask{}, nil
}

func TestImportSelectionAndCredentialBoundary(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	a := delivery.Scope{Workspace: id.NewWorkspace(), User: id.NewUser()}
	stub := &importStub{probe: delivery.RemoteProbeResult{DefaultBranch: "trunk", Branches: []delivery.RemoteRef{{Name: "refs/heads/main"}, {Name: "refs/heads/trunk"}}, Tags: []delivery.RemoteRef{{Name: "refs/tags/v1"}}}}
	svc := delivery.NewImportService(stub, stub, stub, stub, stub, func(_ context.Context, i delivery.RepositoryImport, prev string) (system.BackgroundTask, error) {
		if !id.ValidGitImport(i.ID) || prev != "" || !i.RequiresSecret || i.Selection.Snapshot == nil {
			t.Fatal("invalid reservation")
		}
		return system.BackgroundTask{ID: id.NewTask()}, nil
	})
	input := delivery.ImportInput{ImportSource: delivery.ImportSource{URL: "git@EXAMPLE.org:Owner/Repo.git", SecretID: id.NewSecret().String(), SSHHostFingerprint: "SHA256:example"}, TargetName: "repo", Branches: []string{"main"}}
	job, err := svc.StartImport(ctx, a, input)
	if err != nil || job.Source.URL != "git@example.org:Owner/Repo.git" || job.DefaultBranch != "main" || len(job.Selection.Tags) != 0 || !cmp.Equal(job.Selection.Branches, []string{"refs/heads/main"}) || stub.resolved != 1 || stub.checked != 1 {
		t.Fatalf("selection or SSH authentication: %v", err)
	}
	for _, bad := range []string{"refs/pull/1/head", "refs/tags/v1", "unknown", "main:refs/heads/unsafe", "main"} {
		input.Branches = []string{"refs/heads/main", bad}
		if _, err = svc.StartImport(ctx, a, input); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	stub.hostErr = errors.New("test-private-value: /private/host")
	if _, e := svc.PreviewImport(ctx, a, input.ImportSource); e == nil || strings.Contains(e.Error(), "test-private") || strings.Contains(e.Error(), "/private") {
		t.Fatal("raw hosting failure")
	}
	stub.revoked = true
	before := stub.resolved
	if _, e := svc.PreviewImport(ctx, a, input.ImportSource); e == nil || stub.resolved != before {
		t.Fatal("decrypted a revoked credential")
	}
}

func TestImportWorkerRechecksAuthorizationAndOperation(t *testing.T) {
	t.Parallel()
	for _, denyWorkspace := range []bool{true, false} {
		task := system.BackgroundTask{ID: id.NewTask(), WorkspaceID: id.NewWorkspace(), ActorID: id.NewUser(), OperationID: id.NewOperation(), ResourceID: id.NewGitImport()}
		stub := &importStub{revoked: true, row: delivery.RepositoryImport{ID: task.ResourceID, TaskID: task.ID.String(), OperationID: task.OperationID.String(), Status: "running", RequiresSecret: true, Source: delivery.ImportSource{URL: "https://git.example.org/source", SecretID: id.NewSecret().String()}}}
		if denyWorkspace {
			stub.writeErr = errors.New("workspace revoked")
		}
		svc := delivery.NewImportService(stub, stub, stub, stub, stub, nil)
		old := task
		old.OperationID = id.NewOperation()
		if _, err := svc.ExecuteImport(t.Context(), old); !errors.Is(err, system.ErrTaskCanceled) || stub.cleaned != 0 || stub.checked != 0 {
			t.Fatal("stale attempt modified replacement")
		}
		_, err := svc.ExecuteImport(t.Context(), task)
		if !errors.Is(err, delivery.ErrImportFailed) || stub.row.Status != "failed" || stub.cleaned != 1 || stub.resolved != 0 || stub.called != 0 || denyWorkspace != (stub.checked == 0) {
			t.Errorf("authorization bypass: %v", err)
		}
	}
}
