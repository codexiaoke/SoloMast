package delivery

import (
	"context"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// LFSStatus includes unreferenced uploads in storage totals but never exposes their OIDs.
type LFSStatus struct {
	LFSEnabled              bool
	ObjectCount, TotalBytes int64
	MissingObjects          []LFSPointerRef
}

// LFSHosting confines scanning and deletion to the storage owner.
type LFSHosting interface {
	GetLFSStatus(context.Context, Repository) (LFSStatus, error)
	GCLFSObjects(context.Context, Repository, id.UserID, int) (LFSGCResult, error)
}

// GetLFSStatus restricts pointer paths to principals with repository read access.
func (s *Service) GetLFSStatus(ctx context.Context, a Scope, repo string) (LFSStatus, error) {
	r, err := s.browseRepo(ctx, a, repo)
	if err != nil {
		return LFSStatus{}, err
	}
	result, err := s.host.GetLFSStatus(ctx, r)
	return result, hostError(err)
}

// RunLFSGC records intent before deletion and preserves the outcome across client disconnects.
func (s *Service) RunLFSGC(ctx context.Context, a Scope, repo string, graceHours int) (LFSGCResult, error) {
	r, err := s.authorizeRepo(ctx, a, repo, ActionAdmin)
	if err != nil {
		return LFSGCResult{}, err
	}
	if err = r.writable(); err != nil {
		return LFSGCResult{}, err
	}
	if graceHours < 0 || graceHours > 8760 {
		return LFSGCResult{}, apperr.InvalidArgument("INVALID_LFS_GRACE_PERIOD", "Choose a grace period between 0 and 8760 hours.")
	}
	op := id.NewOperation().String()
	details := map[string]any{"graceHours": graceHours}
	if err = s.store.AuditWrite(ctx, r, a.User.String(), op, "git.lfs.gc.requested", "success", details); err != nil {
		return LFSGCResult{}, err
	}
	result, err := s.host.GCLFSObjects(ctx, r, a.User, graceHours)
	status := "success"
	if err != nil {
		status = "failed"
	}
	details["deletedObjects"], details["reclaimedBytes"] = result.DeletedObjects, result.ReclaimedBytes
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if auditErr := s.store.AuditWrite(finish, r, a.User.String(), op, "git.lfs.gc", status, details); auditErr != nil {
		return result, auditErr
	}
	return result, hostError(err)
}
