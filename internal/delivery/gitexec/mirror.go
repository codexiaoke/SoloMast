package gitexec

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"solomast/internal/delivery"
)

type mirrorRemote struct {
	locator delivery.RemoteLocator
	auth    delivery.RemoteAuth
	policy  delivery.OutboundPolicy
}

// MirrorGuard revalidates the active operation after potentially lengthy remote I/O.
type MirrorGuard struct {
	Actor     string
	Approvals []delivery.MirrorForceAction
	Recheck   func(context.Context) ([]delivery.ProtectionRule, error)
}

// SyncPullMirror publishes selected remote tips in a single local ref transaction.
// The caller holds the repository writer lease and supplies exact approvals.
func (s *Storage) SyncPullMirror(ctx context.Context, repo delivery.Repository, opID string, locator delivery.RemoteLocator,
	scope delivery.MirrorScope, baseline map[string]string, auth delivery.RemoteAuth, policy delivery.OutboundPolicy,
	guard MirrorGuard) (delivery.MirrorSyncResult, error) {
	return s.syncMirror(ctx, repo, opID, delivery.MirrorPull, mirrorRemote{locator, auth, policy}, scope, baseline, guard)
}

// SyncPushMirror sends only the inspected source objects under explicit per-ref leases.
// The caller authorizes the destination and holds the writer lease through verification.
func (s *Storage) SyncPushMirror(ctx context.Context, repo delivery.Repository, opID string, locator delivery.RemoteLocator,
	scope delivery.MirrorScope, baseline map[string]string, auth delivery.RemoteAuth, policy delivery.OutboundPolicy,
	guard MirrorGuard) (delivery.MirrorSyncResult, error) {
	return s.syncMirror(ctx, repo, opID, delivery.MirrorPush, mirrorRemote{locator, auth, policy}, scope, baseline, guard)
}

func (s *Storage) syncMirror(ctx context.Context, repo delivery.Repository, opID string, direction delivery.MirrorDirection,
	remote mirrorRemote, scope delivery.MirrorScope, baseline map[string]string, guard MirrorGuard) (delivery.MirrorSyncResult, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	result := delivery.MirrorSyncResult{NewBaseline: make(map[string]string, len(baseline))}
	maps.Copy(result.NewBaseline, baseline)
	local, err := s.browse(repo)
	if err != nil {
		return result, err
	}
	dir, err := s.stagingPath(opID, true)
	if err != nil {
		return result, err
	}
	// Only the operation that created this directory may remove it.
	if err = os.Mkdir(dir, 0700); err != nil {
		return result, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	format, err := local.output(ctx, "rev-parse", "--show-object-format")
	if err != nil {
		return result, err
	}
	format = strings.TrimSpace(format)
	localRefs, err := s.scopedLocalRefs(ctx, repo, scope)
	if err != nil {
		return result, err
	}
	if direction == delivery.MirrorPush {
		result.MissingLFS, err = local.mirrorLFS(ctx, repo, dir, format, localRefs)
		if err != nil || len(result.MissingLFS) != 0 {
			result.Partial = true
			return result, err
		}
	}
	probe, err := s.ProbeRemote(ctx, remote.locator, remote.auth, remote.policy)
	if err != nil {
		return result, err
	}
	remoteRefs := scopedRemoteRefs(probe, scope)
	if probe.ObjectFormat != format && len(probe.Branches)+len(probe.Tags) != 0 {
		return result, errors.New("mirror object format mismatch")
	}
	source, target, history := localRefs, remoteRefs, local
	if direction == delivery.MirrorPull {
		source, target = remoteRefs, localRefs
		history, err = s.mirrorRepo(ctx, filepath.Join(dir, "source.git"), format)
		if err != nil {
			return result, err
		}
		if err = history.fetchMirrorRefs(ctx, &remote, "", source); err != nil {
			return result, err
		}
	}
	plan, err := delivery.PlanMirrorSync(direction, scope, baseline, source, target, func(old, next string) (bool, error) {
		return history.mirrorAncestor(ctx, old, next)
	})
	if err != nil {
		return result, err
	}
	plan.Locator = remote.locator
	if plan.HasBlockers {
		if err = local.preserveMirrorTargets(ctx, repo.ID, dir, format, remote, plan); err != nil {
			return result, fmt.Errorf("preserve mirror recovery point: %w", err)
		}
	}
	if direction == delivery.MirrorPull {
		// A source that moved while fetching must not substitute a tip or revive a deletion.
		current, err := s.ProbeRemote(ctx, remote.locator, remote.auth, remote.policy)
		if err != nil {
			return result, err
		}
		if !slices.Equal(source, scopedRemoteRefs(current, scope)) {
			return result, ErrRefChanged
		}
	}
	var rules []delivery.ProtectionRule
	if guard.Recheck != nil {
		rules, err = guard.Recheck(ctx)
		if err != nil {
			return result, err
		}
	}
	updates := mirrorUpdates(&result, plan, guard, rules, repo.DefaultBranch)
	if len(updates) == 0 {
		return result, nil
	}
	if direction == delivery.MirrorPush {
		// The LFS scan walks live refs. Do not push a snapshot that disappeared
		// during that scan or while collecting the remote recovery point.
		current, err := s.scopedLocalRefs(ctx, repo, scope)
		if err != nil {
			return result, err
		}
		if !slices.Equal(source, current) {
			return result, ErrRefChanged
		}
		err = local.pushMirrorRefs(ctx, remote, updates, &result, guard)
		return result, err
	}
	var tips []string
	for _, ref := range updates {
		if ref.SourceOID != "" {
			tips = append(tips, ref.SourceOID)
		}
	}
	result.MissingLFS, err = s.missingRevisionLFS(ctx, repo, history, tips...)
	if err != nil {
		return result, err
	}
	if len(result.MissingLFS) > 0 {
		result.Partial = true
		return result, nil
	}
	if err = local.publishMirrorRefs(ctx, repo, history.dir, updates, guard, rules); err != nil {
		return result, err
	}
	for _, ref := range updates {
		confirmMirrorRef(&result, ref)
	}
	return result, nil
}

func (s *Storage) scopedLocalRefs(ctx context.Context, repo delivery.Repository, scope delivery.MirrorScope) ([]delivery.Ref, error) {
	refs, err := s.Refs(ctx, repo)
	if err != nil {
		return nil, err
	}
	refs = slices.DeleteFunc(refs, func(r delivery.Ref) bool { return !scope.Matches(r.Name) })
	for _, ref := range refs {
		if !validRemoteRef(ref.Name) || !validOID(ref.OID) {
			return nil, errMalformed
		}
	}
	return refs, nil
}

func scopedRemoteRefs(probe delivery.RemoteProbeResult, scope delivery.MirrorScope) []delivery.Ref {
	var refs []delivery.Ref
	for _, group := range [][]delivery.RemoteRef{probe.Branches, probe.Tags} {
		for _, ref := range group {
			if scope.Matches(ref.Name) {
				refs = append(refs, delivery.Ref{Name: ref.Name, OID: ref.OID})
			}
		}
	}
	return refs
}

func mirrorUpdates(result *delivery.MirrorSyncResult, plan delivery.MirrorSyncPlan, guard MirrorGuard, rules []delivery.ProtectionRule, defaultBranch string) []delivery.MirrorRefPlan {
	approved := make(map[string]delivery.MirrorForceAction, len(guard.Approvals))
	for _, a := range guard.Approvals {
		approved[a.Ref] = a
	}
	var updates []delivery.MirrorRefPlan
	for _, ref := range slices.Concat(plan.SafeChanges, plan.BlockedChanges) {
		if ref.Action == delivery.MirrorNoop {
			confirmMirrorRef(result, ref)
			continue
		}
		approval, ok := approved[ref.Name]
		if ok && approval != ref.ForceAction() {
			ref.BlockedReason = "approval_changed"
		}
		if plan.Direction == delivery.MirrorPull && strings.HasPrefix(ref.Name, heads) {
			decision := delivery.EvaluateDirectRefChange(rules, delivery.DirectRefChangeInput{
				UserID: guard.Actor, Branch: ref.Name, DefaultBranch: defaultBranch, Delete: ref.SourceOID == "",
				ForcePush: ref.SourceOID != "" && (ref.Action == delivery.MirrorNonFastForward || ref.Action == delivery.MirrorDiverged),
			})
			if !decision.Allowed {
				ref.BlockedReason = "protection_rule"
				result.Blocked = append(result.Blocked, ref)
				continue
			}
		}
		if ref.BlockedReason != "" {
			if !ok || approval != ref.ForceAction() || ref.TargetOID == "" {
				result.Blocked = append(result.Blocked, ref)
				continue
			}
			ref.ApprovedForce = true
		}
		updates = append(updates, ref)
	}
	result.Partial = len(result.Blocked) != 0
	return updates
}

func confirmMirrorRef(result *delivery.MirrorSyncResult, ref delivery.MirrorRefPlan) {
	if ref.SourceOID == "" {
		delete(result.NewBaseline, ref.Name)
	} else {
		result.NewBaseline[ref.Name] = ref.SourceOID
	}
	if ref.Action != delivery.MirrorNoop {
		result.Applied = append(result.Applied, ref)
	}
}

func (s *Storage) mirrorRepo(ctx context.Context, dir, format string) (browseRepo, error) {
	if err := os.Mkdir(dir, 0700); err != nil {
		return browseRepo{}, err
	}
	if err := s.command(ctx, "-c", "core.hooksPath=/dev/null", "init", "--bare", "--template=", "--initial-branch=main",
		"--object-format="+format, dir).Run(); err != nil {
		return browseRepo{}, fmt.Errorf("initialize mirror staging: %w", err)
	}
	return browseRepo{s, dir}, nil
}

// Empty destination names import objects into the live repository without writing refs.
func (b browseRepo) fetchMirrorRefs(ctx context.Context, remote *mirrorRemote, localDir string, refs []delivery.Ref) error {
	if len(refs) == 0 {
		return nil
	}
	args := []string{"fetch", "--atomic", "--no-tags", "--no-recurse-submodules", "--no-write-fetch-head", "--no-auto-maintenance", "--"}
	if remote != nil {
		args = append(args, remote.locator.RedactedURL())
	} else {
		args = append(args, localDir)
	}
	var verify strings.Builder
	for _, ref := range refs {
		if !validOID(ref.OID) || ref.Name != "" && !validRemoteRef(ref.Name) {
			return ErrInvalidQuery
		}
		spec := ref.OID
		if ref.Name != "" {
			spec += ":" + ref.Name
			fmt.Fprintf(&verify, "verify %s %s\n", ref.Name, ref.OID)
		}
		args = append(args, spec)
	}
	var err error
	if remote != nil {
		_, err = b.storage.remoteGit(ctx, remote.locator, remote.auth, remote.policy, nil, append([]string{"--git-dir=" + b.dir}, args...)...)
	} else {
		_, err = b.write(ctx, nil, []string{"GIT_ALLOW_PROTOCOL=file", "GIT_NO_REPLACE_OBJECTS=1"}, args...)
	}
	if err != nil {
		return fmt.Errorf("fetch mirror objects: %w", err)
	}
	// Git may skip a ref at a shallow boundary. Neither the ancestry check nor
	// an approved overwrite can rely on an incomplete staging or recovery copy.
	if verify.Len() != 0 {
		if err = requireAbsent(filepath.Join(b.dir, "shallow")); err != nil {
			return fmt.Errorf("incomplete mirror history: %w", err)
		}
		if _, err = b.write(ctx, strings.NewReader(verify.String()), nil, "update-ref", "--stdin", "--no-deref"); err != nil {
			return fmt.Errorf("verify mirror snapshot: %w", err)
		}
	}
	return nil
}

func (b browseRepo) mirrorAncestor(ctx context.Context, old, next string) (bool, error) {
	// An unrelated old target may be absent from the full source history after a rewrite.
	if _, err := b.output(ctx, "rev-parse", "--quiet", "--verify", old+"^{commit}"); err != nil {
		if noMatch(err) {
			return false, nil
		}
		return false, err
	}
	_, err := b.output(ctx, "merge-base", "--is-ancestor", old, next)
	if noMatch(err) {
		return false, nil
	}
	return err == nil, err
}

func (b browseRepo) mirrorLFS(ctx context.Context, repo delivery.Repository, dir, format string, refs []delivery.Ref) ([]delivery.LFSPointerRef, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	missing, err := b.storage.MissingLFSObjects(ctx, repo)
	if err != nil || len(missing) == 0 {
		return nil, err
	}
	// The repository-wide scan also includes private review refs. Recheck the
	// selected graph so unrelated missing assets cannot block a scoped push.
	stage, err := b.storage.mirrorRepo(ctx, filepath.Join(dir, "selected.git"), format)
	if err != nil {
		return nil, err
	}
	if err = stage.fetchMirrorRefs(ctx, nil, b.dir, refs); err != nil {
		return nil, err
	}
	selected, err := missingLFS(ctx, stage)
	if err != nil {
		return nil, err
	}
	missing = nil
	for _, p := range selected {
		found, size, err := b.storage.HasLFSObject(ctx, repo, p.OID)
		if err != nil {
			return nil, err
		}
		if !found || p.Size != size {
			missing = append(missing, p)
		}
	}
	return missing, nil
}

// Recovery refs must never be advertised by the hosted repository or sent to a mirror.
func (b browseRepo) preserveMirrorTargets(ctx context.Context, repoID, dir, format string, remote mirrorRemote, plan delivery.MirrorSyncPlan) error {
	base := filepath.Join(b.storage.root, "mirror-recovery")
	if err := ensureDir(base); err != nil {
		return err
	}
	base = filepath.Join(base, repoID)
	if err := ensureDir(base); err != nil {
		return err
	}
	dst := filepath.Join(base, filepath.Base(dir)+".git")
	if err := requireAbsent(dst); err != nil {
		return err
	}
	recovery, err := b.storage.mirrorRepo(ctx, filepath.Join(dir, "previous.git"), format)
	if err != nil {
		return err
	}
	var refs []delivery.Ref
	for _, ref := range plan.BlockedChanges {
		refs = append(refs, delivery.Ref{Name: ref.Name, OID: ref.TargetOID})
	}
	var origin *mirrorRemote
	if plan.Direction == delivery.MirrorPush {
		origin = &remote
	}
	if err = recovery.fetchMirrorRefs(ctx, origin, b.dir, refs); err != nil {
		return err
	}
	return os.Rename(recovery.dir, dst)
}

func (b browseRepo) publishMirrorRefs(ctx context.Context, repo delivery.Repository, stage string, updates []delivery.MirrorRefPlan, guard MirrorGuard, rules []delivery.ProtectionRule) error {
	var objects []delivery.Ref
	deletesBranch := false
	for _, ref := range updates {
		if ref.SourceOID != "" {
			objects = append(objects, delivery.Ref{OID: ref.SourceOID})
		} else if strings.HasPrefix(ref.Name, heads) {
			deletesBranch = true
		}
	}
	if err := b.fetchMirrorRefs(ctx, nil, stage, objects); err != nil {
		return err
	}
	var tx strings.Builder
	tx.WriteString("start\n")
	var head string
	if deletesBranch {
		current, err := b.output(ctx, "symbolic-ref", "--quiet", "HEAD")
		if err != nil {
			return err
		}
		head = strings.TrimSuffix(current, "\n")
		if !validRemoteRef(head) || !strings.HasPrefix(head, heads) {
			return ErrInvalidQuery
		}
		// Git already locks HEAD when updating its referent and rejects a second lock.
		if !slices.ContainsFunc(updates, func(r delivery.MirrorRefPlan) bool { return r.Name == head }) {
			fmt.Fprintf(&tx, "symref-verify HEAD %s\n", head)
		}
	}
	for _, ref := range updates {
		switch {
		case ref.TargetOID == "":
			fmt.Fprintf(&tx, "create %s %s\n", ref.Name, ref.SourceOID)
		case ref.SourceOID == "":
			if ref.Name == head || ref.Name == heads+repo.DefaultBranch {
				return ErrProtectedDefaultBranch
			}
			fmt.Fprintf(&tx, "delete %s %s\n", ref.Name, ref.TargetOID)
		default:
			fmt.Fprintf(&tx, "update %s %s %s\n", ref.Name, ref.SourceOID, ref.TargetOID)
		}
	}
	tx.WriteString("prepare\ncommit\n")
	// Fetch imports objects only. The final policy check must follow that potentially long copy.
	if guard.Recheck != nil {
		current, err := guard.Recheck(ctx)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(rules, current) {
			return delivery.MirrorChanged()
		}
	}
	if _, err := b.write(ctx, strings.NewReader(tx.String()), nil, "update-ref", "--stdin", "--no-deref"); err != nil {
		return fmt.Errorf("publish mirror transaction: %w", err)
	}
	return nil
}

func (b browseRepo) pushMirrorRefs(ctx context.Context, remote mirrorRemote, updates []delivery.MirrorRefPlan, result *delivery.MirrorSyncResult, guard MirrorGuard) error {
	args := []string{"--git-dir=" + b.dir, "--no-replace-objects", "push", "--no-recurse-submodules", "--no-follow-tags"}
	for _, ref := range updates {
		// The empty expectation on creates is intentional: even a new name can race.
		args = append(args, "--force-with-lease="+ref.Name+":"+ref.TargetOID)
	}
	args = append(args, "--", remote.locator.RedactedURL())
	for _, ref := range updates {
		source := ref.SourceOID
		if source != "" {
			// Push matches literal branch names before parsing revisions. Force object
			// resolution without peeling a tag or following an out-of-scope hex name.
			source += "^{object}"
		}
		args = append(args, source+":"+ref.Name)
	}
	admitted := false
	beforeStart := func(ctx context.Context) error {
		if guard.Recheck != nil {
			if _, err := guard.Recheck(ctx); err != nil {
				return err
			}
		}
		admitted = true
		return nil
	}
	_, pushErr := b.storage.remoteGit(ctx, remote.locator, remote.auth, remote.policy, beforeStart, args...)
	if !admitted {
		return pushErr
	}
	// A server can accept some refs before rejecting another or losing its reply.
	// Reconcile even a failed push without automatically retrying any ref.
	current, err := b.storage.ProbeRemote(ctx, remote.locator, remote.auth, remote.policy)
	if err != nil {
		result.Partial = true
		return errors.Join(pushErr, err)
	}
	actual := make(map[string]string)
	for _, ref := range scopedRemoteRefs(current, delivery.MirrorScope{}) {
		actual[ref.Name] = ref.OID
	}
	for _, ref := range updates {
		if actual[ref.Name] == ref.SourceOID {
			confirmMirrorRef(result, ref)
			continue
		}
		ref.BlockedReason = "remote target did not match the requested update"
		result.Blocked = append(result.Blocked, ref)
		result.Partial = true
		err = ErrRefChanged
	}
	if pushErr != nil {
		return fmt.Errorf("push mirror: %w", errors.Join(pushErr, err))
	}
	return err
}
