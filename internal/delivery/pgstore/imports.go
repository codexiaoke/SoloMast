package pgstore

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"solomast/internal/access"
	"solomast/internal/delivery"
	"solomast/internal/delivery/pgstore/dbgen"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
)

// ImportForRepository exposes only the attempt and publication evidence to the host role.
func (s *Store) ImportForRepository(ctx context.Context, r delivery.Repository) (string, string, *delivery.ImportVerification, error) {
	row, err := s.q.ImportForRepository(ctx, dbgen.ImportForRepositoryParams{WorkspaceID: r.WorkspaceID, RepositoryID: &r.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", nil, nil
	}
	var v *delivery.ImportVerification
	if err == nil && row.Verification != nil {
		err = json.Unmarshal(row.Verification, &v)
	}
	return row.OperationID, row.Status, v, err
}

func (s *Store) auditImport(ctx context.Context, tx pgx.Tx, i delivery.RepositoryImport, action string) error {
	result := access.AuditResultSuccess
	if action == "failed" {
		result = access.AuditResultFailed
	}
	return s.audit(ctx, tx, access.AuditEntry{
		ID: id.NewAudit(), WorkspaceID: id.WorkspaceID(i.WorkspaceID), ActorID: id.UserID(i.OwnerID), OperationID: id.OperationID(i.OperationID),
		Action: "git.import." + action, TargetType: "repository_import", TargetID: i.ID, Result: result,
		Details: map[string]any{"repositoryId": i.RepositoryID, "taskId": i.TaskID},
	})
}

// ReserveImportTx runs in the task center transaction, including path ownership and audit.
func (s *Store) ReserveImportTx(ctx context.Context, tx pgx.Tx, i delivery.RepositoryImport, previous string) error {
	q := s.q.WithTx(tx)
	if previous != "" {
		n, err := q.RetryImport(ctx, dbgen.RetryImportParams{WorkspaceID: i.WorkspaceID, OwnerID: i.OwnerID, ID: i.ID,
			OperationID: i.OperationID, TaskID: &i.TaskID, PreviousOperation: previous})
		if err != nil {
			return err
		}
		if n != 1 {
			return delivery.ImportChanged()
		}
		return s.auditImport(ctx, tx, i, "retry")
	}
	n, err := q.Reserve(ctx, dbgen.ReserveParams{WorkspaceID: i.WorkspaceID, ID: i.RepositoryID, OwnerID: i.OwnerID,
		Name: i.TargetName, DefaultBranch: i.DefaultBranch, Description: i.Description})
	if err != nil {
		return err
	}
	if n != 1 {
		return delivery.NameTaken()
	}
	if err = claimPath(ctx, q, delivery.Repository{ID: i.RepositoryID, WorkspaceID: i.WorkspaceID}, i.TargetName); err != nil {
		return err
	}
	src := i.Source
	loc, err := delivery.ParseRemoteLocator(src.URL)
	if err != nil || i.Selection.Snapshot == nil || loc != i.Selection.Snapshot.Locator {
		return errors.New("invalid import snapshot")
	}
	in := dbgen.InsertImportParams{ID: i.ID, WorkspaceID: i.WorkspaceID, OwnerID: i.OwnerID, RepositoryID: &i.RepositoryID,
		OperationID: i.OperationID, TaskID: &i.TaskID, TargetName: i.TargetName, DefaultBranch: i.DefaultBranch, Description: i.Description,
		SourceUrl: loc.RedactedURL(), CanonicalKey: loc.CanonicalKey(), AuthUsername: src.AuthUsername,
		SshKnownHost: src.SSHKnownHost, SshHostFingerprint: src.SSHHostFingerprint}
	if src.SecretID != "" {
		in.SecretID = &src.SecretID
		in.RequiresSecret = true
	}
	if in.SelectedBranches, err = json.Marshal(i.Selection.Branches); err != nil {
		return err
	}
	if in.SelectedTags, err = json.Marshal(i.Selection.Tags); err != nil {
		return err
	}
	if in.PreviewSnapshot, err = json.Marshal(i.Selection.Snapshot); err != nil {
		return err
	}
	if err = q.InsertImport(ctx, in); err != nil {
		return err
	}
	return s.auditImport(ctx, tx, i, "start")
}

func toImport(row dbgen.DeliveryRepositoryImport) (delivery.RepositoryImport, error) {
	imp := delivery.RepositoryImport{ID: row.ID, WorkspaceID: row.WorkspaceID, OwnerID: row.OwnerID, OperationID: row.OperationID,
		TargetName: row.TargetName, DefaultBranch: row.DefaultBranch, Description: row.Description, RequiresSecret: row.RequiresSecret,
		Source: delivery.ImportSource{URL: row.SourceUrl, AuthUsername: row.AuthUsername, SSHKnownHost: row.SshKnownHost, SSHHostFingerprint: row.SshHostFingerprint},
		Status: row.Status, ErrorCode: row.ErrorCode, ErrorMessage: row.ErrorMessage,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, FinishedAt: row.FinishedAt}
	if row.RepositoryID != nil {
		imp.RepositoryID = *row.RepositoryID
	}
	if row.TaskID != nil {
		imp.TaskID = *row.TaskID
	}
	if row.SecretID != nil {
		imp.Source.SecretID = *row.SecretID
	}
	if err := json.Unmarshal(row.SelectedBranches, &imp.Selection.Branches); err != nil {
		return imp, err
	}
	if err := json.Unmarshal(row.SelectedTags, &imp.Selection.Tags); err != nil {
		return imp, err
	}
	if row.PreviewSnapshot != nil {
		if err := json.Unmarshal(row.PreviewSnapshot, &imp.Selection.Snapshot); err != nil {
			return imp, err
		}
	}
	if row.Verification != nil {
		if err := json.Unmarshal(row.Verification, &imp.Verification); err != nil {
			return imp, err
		}
	}
	return imp, nil
}

// GetImport never looks up a job by its opaque ID alone.
func (s *Store) GetImport(ctx context.Context, a delivery.Scope, key string) (delivery.RepositoryImport, error) {
	row, err := s.q.GetImport(ctx, dbgen.GetImportParams{WorkspaceID: a.Workspace.String(), OwnerID: a.User.String(), ID: key})
	if errors.Is(err, pgx.ErrNoRows) {
		return delivery.RepositoryImport{}, delivery.ImportMissing()
	}
	if err != nil {
		return delivery.RepositoryImport{}, err
	}
	return toImport(row)
}

// ListImports limits results inside the owner's workspace partition.
func (s *Store) ListImports(ctx context.Context, a delivery.Scope, limit, offset int32) ([]delivery.RepositoryImport, error) {
	rows, err := s.q.ListImports(ctx, dbgen.ListImportsParams{WorkspaceID: a.Workspace.String(), OwnerID: a.User.String(), PageLimit: limit, PageOffset: offset})
	if err != nil {
		return nil, err
	}
	out := make([]delivery.RepositoryImport, len(rows))
	for n, row := range rows {
		if out[n], err = toImport(row); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ClaimImport prevents a delayed attempt from taking over its replacement.
func (s *Store) ClaimImport(ctx context.Context, i delivery.RepositoryImport) error {
	n, err := s.q.ClaimImport(ctx, dbgen.ClaimImportParams{WorkspaceID: i.WorkspaceID, OwnerID: i.OwnerID, ID: i.ID, OperationID: i.OperationID})
	if err == nil && n != 1 {
		return delivery.ImportChanged()
	}
	return err
}

// FenceImportPublication makes rename recoverable without holding row locks over Git I/O.
func (s *Store) FenceImportPublication(ctx context.Context, i delivery.RepositoryImport) error {
	report, err := json.Marshal(i.Verification)
	if err != nil {
		return err
	}
	n, err := s.q.FenceImportPublication(ctx, dbgen.FenceImportPublicationParams{WorkspaceID: i.WorkspaceID,
		OwnerID: i.OwnerID, ID: i.ID, OperationID: i.OperationID, Verification: report})
	if err == nil && n != 1 {
		return delivery.ImportChanged()
	}
	return err
}

// FinishImport commits visibility, final evidence and the audit receipt together.
func (s *Store) FinishImport(ctx context.Context, i delivery.RepositoryImport) (delivery.RepositoryImport, error) {
	var row dbgen.DeliveryRepositoryImport
	var report []byte
	if i.Status == "partial" && i.Verification != nil {
		data, err := json.Marshal(i.Verification)
		if err != nil {
			return delivery.RepositoryImport{}, err
		}
		report = data
	}
	err := pgdb.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := s.q.WithTx(tx)
		var err error
		row, err = q.FinishImport(ctx, dbgen.FinishImportParams{WorkspaceID: i.WorkspaceID, OwnerID: i.OwnerID, ID: i.ID,
			OperationID: i.OperationID, Status: i.Status, ErrorCode: i.ErrorCode, ErrorMessage: i.ErrorMessage, Report: report})
		if errors.Is(err, pgx.ErrNoRows) {
			return delivery.ImportChanged()
		}
		if err != nil {
			return err
		}
		if i.Status == "succeeded" {
			n, err := q.PublishImportedRepository(ctx, dbgen.PublishImportedRepositoryParams{WorkspaceID: i.WorkspaceID, OwnerID: i.OwnerID, ID: i.ID, OperationID: i.OperationID})
			if err != nil {
				return err
			}
			if n != 1 {
				return delivery.ImportChanged()
			}
		}
		return s.auditImport(ctx, tx, i, i.Status)
	})
	if err != nil {
		return delivery.RepositoryImport{}, err
	}
	return toImport(row)
}
