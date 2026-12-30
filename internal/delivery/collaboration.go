package delivery

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// GrantReader loads independent sources for one user or, with an empty user, for administration.
type GrantReader interface {
	CanReadRepository(ctx context.Context, workspace, repo, actor string) (bool, error)
	Grants(context.Context, Repository, string) ([]RepositoryGrant, error)
}

// CollaborationStore keeps permission mutations and their audits in the same transaction.
type CollaborationStore interface {
	GrantReader
	CreateGrant(context.Context, Repository, string, RepositoryGrant) error
	RevokeGrant(context.Context, Repository, string, string) error
	ProtectionRules(context.Context, Repository) ([]ProtectionRule, error)
	CreateProtectionRule(context.Context, Repository, string, ProtectionRule) (ProtectionRule, error)
	UpdateProtectionRule(context.Context, Repository, string, string, ProtectionRulePatch) (ProtectionRule, error)
	DeleteProtectionRule(context.Context, Repository, string, string) error
	AuditWrite(ctx context.Context, r Repository, actor, operation, action, result string, details map[string]any) error
}

// RepositoryPermissions evaluates fresh grants for panel requests and transport checks alike.
func RepositoryPermissions(ctx context.Context, store GrantReader, r Repository, user string) (EffectivePermissions, error) {
	// Ownership of a private fork cannot outlive access to its protected ancestors.
	if r.ForkPrivateUpstream {
		if r.ForkParentWorkspaceID == nil || r.ForkParentRepositoryID == nil {
			return EffectivePermissions{}, nil
		}
		allowed, err := store.CanReadRepository(ctx, *r.ForkParentWorkspaceID, *r.ForkParentRepositoryID, user)
		if err != nil || !allowed {
			return EffectivePermissions{}, err
		}
	}
	var grants []RepositoryGrant
	if user != "" && user != r.OwnerID && r.DeletedAt == nil {
		var err error
		grants, err = store.Grants(ctx, r, user)
		if err != nil {
			return nil, err
		}
	}
	return ComputeEffectivePermissions(time.Now(), r, user, grants), nil
}

// ListGrants includes expired entries until they are explicitly revoked.
func (s *Service) ListGrants(ctx context.Context, a Scope, repo string) ([]RepositoryGrant, error) {
	r, err := s.authorizeRepo(ctx, a, repo, ActionAdmin)
	if err != nil {
		return nil, err
	}
	return s.store.Grants(ctx, r, "")
}

func validGrant(g RepositoryGrant) bool {
	if _, err := id.ParseUser(g.UserID); err != nil || g.ExpiresAt != nil && !g.ExpiresAt.After(time.Now()) {
		return false
	}
	switch g.SourceKind {
	case GrantOwner:
		return false
	case GrantDirect:
		if g.SourceID != "" {
			return false
		}
	case GrantProject:
		if _, err := id.ParseProject(g.SourceID); err != nil {
			return false
		}
	default:
		return false
	}
	switch g.Role {
	case "":
		if len(g.ExtraActions) == 0 {
			return false
		}
	case RoleViewer, RoleContributor, RoleDeveloper, RoleMaintainer, RoleAdmin:
	default:
		return false
	}
	seen := make(map[RepositoryAction]bool)
	for _, action := range g.ExtraActions {
		switch action {
		case ActionRead, ActionWrite, ActionContribute, ActionReview, ActionMerge, ActionRelease, ActionAdmin, ActionPublish:
		default:
			return false
		}
		if seen[action] {
			return false
		}
		seen[action] = true
	}
	return true
}

// CheckGrantDelegation bounds a delegated administrator by current actions and the last admin expiry.
func CheckGrantDelegation(ctx context.Context, store GrantReader, r Repository, actor string, input RepositoryGrant) error {
	if actor == r.OwnerID {
		return nil
	}
	denied := apperr.Forbidden("FORBIDDEN", "You cannot delegate these repository permissions.")
	if actor == input.UserID {
		return denied
	}
	grants, err := store.Grants(ctx, r, actor)
	if err != nil {
		return err
	}
	now := time.Now()
	perms := ComputeEffectivePermissions(now, r, actor, grants)
	if !perms[ActionAdmin] || !perms[ActionRead] {
		return denied
	}
	for _, actions := range [][]RepositoryAction{roleActions[input.Role], input.ExtraActions} {
		for _, action := range actions {
			if !perms[action] {
				return denied
			}
		}
	}
	for _, g := range grants {
		if g.activeFor(now, r, actor) && (g.Role == RoleAdmin || slices.Contains(g.ExtraActions, ActionAdmin)) &&
			(g.ExpiresAt == nil || input.ExpiresAt != nil && !input.ExpiresAt.After(*g.ExpiresAt)) {
			return nil
		}
	}
	return denied
}

// CreateGrant records one revocable source. Only the authenticated scope supplies its identity.
func (s *Service) CreateGrant(ctx context.Context, a Scope, repo string, input RepositoryGrant) (RepositoryGrant, error) {
	r, err := s.authorizeRepo(ctx, a, repo, ActionAdmin)
	if err != nil {
		return RepositoryGrant{}, err
	}
	if err = r.ready(); err != nil {
		return RepositoryGrant{}, err
	}
	if input.SourceKind == "" {
		input.SourceKind = GrantDirect
	}
	if !validGrant(input) {
		return RepositoryGrant{}, apperr.InvalidArgument("INVALID_GIT_GRANT", "Specify a valid member, source, role or actions and a future expiry.")
	}
	if err = CheckGrantDelegation(ctx, s.store, r, a.User.String(), input); err != nil {
		return RepositoryGrant{}, err
	}
	input.ID, input.WorkspaceID, input.RepositoryID, input.RevokedAt = id.NewGitGrant(), r.WorkspaceID, r.ID, nil
	if input.ExtraActions == nil {
		input.ExtraActions = []RepositoryAction{}
	}
	if err = s.store.CreateGrant(ctx, r, a.User.String(), input); err != nil {
		return RepositoryGrant{}, err
	}
	return input, nil
}

// RevokeGrant leaves all other sources for the same user intact.
func (s *Service) RevokeGrant(ctx context.Context, a Scope, repo, grantID string) error {
	r, err := s.authorizeRepo(ctx, a, repo, ActionAdmin)
	if err != nil {
		return err
	}
	if !id.ValidGitGrant(grantID) {
		return apperr.InvalidArgument("INVALID_GIT_GRANT", "Invalid grant ID.")
	}
	return s.store.RevokeGrant(ctx, r, a.User.String(), grantID)
}

// ProtectionRulePatch distinguishes omitted flags from explicit false and empty arrays.
type ProtectionRulePatch struct {
	Pattern                                             *string
	DenyForcePush, DenyDelete, RequirePullRequest       *bool
	RequiredApprovals                                   *int
	DismissStaleApprovals, DisallowSelfApproval         *bool
	RequireConversationResolution, RequireLinearHistory *bool
	RequiredChecks, BypassUserIDs                       *[]string
}

func validPattern(pattern string) bool {
	if !utf8.ValidString(pattern) || utf8.RuneCountInString(pattern) > 255 || branchName(pattern) != pattern ||
		pattern == "" || pattern == "HEAD" || strings.HasPrefix(pattern, "refs/") || strings.HasPrefix(pattern, "-") ||
		strings.ContainsAny(pattern, "~^:?\\[") || strings.Contains(pattern, "..") || strings.Contains(pattern, "@{") ||
		strings.HasSuffix(pattern, ".") || strings.IndexFunc(pattern, unicode.IsSpace) >= 0 || strings.IndexFunc(pattern, unicode.IsControl) >= 0 {
		return false
	}
	for part := range strings.SplitSeq(pattern, "/") {
		if strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}

func (p ProtectionRulePatch) valid() bool {
	if p == (ProtectionRulePatch{}) || p.Pattern != nil && !validPattern(*p.Pattern) ||
		p.RequiredApprovals != nil && (*p.RequiredApprovals < 0 || *p.RequiredApprovals > 20) {
		return false
	}
	for _, list := range []*[]string{p.RequiredChecks, p.BypassUserIDs} {
		if list == nil {
			continue
		}
		seen := make(map[string]bool)
		for _, value := range *list {
			if seen[value] || strings.TrimSpace(value) == "" || strings.IndexFunc(value, unicode.IsControl) >= 0 {
				return false
			}
			if list == p.RequiredChecks && (!utf8.ValidString(value) || utf8.RuneCountInString(value) > 255) {
				return false
			}
			if list == p.BypassUserIDs {
				if _, err := id.ParseUser(value); err != nil {
					return false
				}
			}
			seen[value] = true
		}
	}
	return true
}

// ListProtectionRules lets readers discover restrictions before editing.
func (s *Service) ListProtectionRules(ctx context.Context, a Scope, repo string) ([]ProtectionRule, error) {
	r, err := s.Get(ctx, a, repo)
	if err != nil {
		return nil, err
	}
	return s.store.ProtectionRules(ctx, r)
}

func ruleValue[T any](field *T, fallback T) T {
	if field == nil {
		return fallback
	}
	return *field
}

// CreateProtectionRule defaults destructive changes to denied.
func (s *Service) CreateProtectionRule(ctx context.Context, a Scope, repo string, p ProtectionRulePatch) (ProtectionRule, error) {
	r, err := s.authorizeRepo(ctx, a, repo, ActionAdmin)
	if err != nil {
		return ProtectionRule{}, err
	}
	if err = r.ready(); err != nil {
		return ProtectionRule{}, err
	}
	if p.Pattern == nil || !p.valid() {
		return ProtectionRule{}, invalidRule()
	}
	rule := ProtectionRule{
		ID: id.NewGitProtectionRule(), Pattern: *p.Pattern,
		DenyForcePush: ruleValue(p.DenyForcePush, true), DenyDelete: ruleValue(p.DenyDelete, true),
		RequirePullRequest: ruleValue(p.RequirePullRequest, false), RequiredApprovals: ruleValue(p.RequiredApprovals, 0),
		DismissStaleApprovals: ruleValue(p.DismissStaleApprovals, true), DisallowSelfApproval: ruleValue(p.DisallowSelfApproval, true),
		RequireConversationResolution: ruleValue(p.RequireConversationResolution, false), RequireLinearHistory: ruleValue(p.RequireLinearHistory, false),
		RequiredChecks: ruleValue(p.RequiredChecks, []string{}), BypassUserIDs: ruleValue(p.BypassUserIDs, []string{}),
	}
	return s.store.CreateProtectionRule(ctx, r, a.User.String(), rule)
}

func invalidRule() error {
	return apperr.InvalidArgument("INVALID_PROTECTION_RULE", "Specify a valid branch pattern and protection settings.")
}

// UpdateProtectionRule changes only fields supplied by an administrator.
func (s *Service) UpdateProtectionRule(ctx context.Context, a Scope, repo, ruleID string, p ProtectionRulePatch) (ProtectionRule, error) {
	r, err := s.authorizeRepo(ctx, a, repo, ActionAdmin)
	if err != nil {
		return ProtectionRule{}, err
	}
	if !id.ValidGitProtectionRule(ruleID) || !p.valid() {
		return ProtectionRule{}, invalidRule()
	}
	return s.store.UpdateProtectionRule(ctx, r, a.User.String(), ruleID, p)
}

// DeleteProtectionRule removes one rule without affecting overlapping patterns.
func (s *Service) DeleteProtectionRule(ctx context.Context, a Scope, repo, ruleID string) error {
	r, err := s.authorizeRepo(ctx, a, repo, ActionAdmin)
	if err != nil {
		return err
	}
	if !id.ValidGitProtectionRule(ruleID) {
		return invalidRule()
	}
	return s.store.DeleteProtectionRule(ctx, r, a.User.String(), ruleID)
}

func (s *Service) allowBranch(ctx context.Context, r Repository, a Scope, branch string, deletion bool) error {
	if !ValidBranch(branch) {
		return apperr.InvalidArgument("INVALID_BRANCH", "Invalid branch name.")
	}
	rules, err := s.store.ProtectionRules(ctx, r)
	if err != nil {
		return err
	}
	decision := EvaluateDirectRefChange(rules, DirectRefChangeInput{
		Branch: "refs/heads/" + branch, DefaultBranch: r.DefaultBranch, UserID: a.User.String(), Delete: deletion,
	})
	if decision.Allowed {
		return nil
	}
	v := decision.Violations[0]
	if v.Code == "PULL_REQUEST_REQUIRED" {
		return apperr.Conflict(v.Code, "Commit to a new branch and submit a pull request.")
	}
	return apperr.Conflict(v.Code, v.Message)
}

func (a Scope) commitIdentity() CommitIdentity {
	person := CommitIdentity{Name: a.Username, Email: a.User.String() + "@users.noreply.solomast.invalid", When: time.Now().UTC()}
	if !person.Valid() {
		person.Name = a.User.String()
	}
	return person
}

type refWrite struct {
	name          string
	tag, deleting bool
	expectedOID   string
}

func (s *Service) write(ctx context.Context, a Scope, repo, action string, target refWrite, apply func(Repository, map[string]any) error) error {
	r, err := s.authorizeRepo(ctx, a, repo, ActionWrite)
	if err != nil {
		return err
	}
	if err = s.writableRefs(ctx, r); err != nil {
		return err
	}
	if target.deleting && target.expectedOID == "" {
		return apperr.InvalidArgument("INVALID_GIT_REQUEST", "Specify the expected object ID.")
	}
	details := map[string]any{}
	if target.tag {
		// Do not send invalid or unbounded ref names into the JSONB audit log.
		if target.name == "" || len(target.name) > 1024 || strings.IndexFunc(target.name, unicode.IsControl) >= 0 {
			return apperr.InvalidArgument("INVALID_GIT_REQUEST", "Invalid tag name.")
		}
		details["tag"] = target.name
	} else {
		if err := s.allowBranch(ctx, r, a, target.name, target.deleting); err != nil {
			return err
		}
		details["branch"] = target.name
	}
	// Keep a durable intent before Git I/O. A disconnect must not cancel the completion audit.
	op := id.NewOperation().String()
	if err = s.store.AuditWrite(ctx, r, a.User.String(), op, action+".requested", "success", details); err != nil {
		return err
	}
	err = apply(r, details)
	result := "success"
	if err != nil {
		result = "failed"
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if auditErr := s.store.AuditWrite(finish, r, a.User.String(), op, action, result, details); auditErr != nil {
		return auditErr
	}
	if err == nil {
		s.emit(ctx, r, op, "push", action, details)
	}
	return hostError(err)
}

// CreateBranch protects new refs as well as updates to existing branches.
func (s *Service) CreateBranch(ctx context.Context, a Scope, repo, name, startRef string) error {
	return s.write(ctx, a, repo, "git.branch.create", refWrite{name: name}, func(r Repository, _ map[string]any) error {
		return s.host.CreateBranch(ctx, r, a.User, name, startRef)
	})
}

// DeleteBranch binds deletion to the tip confirmed by the caller.
func (s *Service) DeleteBranch(ctx context.Context, a Scope, repo, name, expectedOID string) error {
	return s.write(ctx, a, repo, "git.branch.delete", refWrite{name: name, deleting: true, expectedOID: expectedOID}, func(r Repository, _ map[string]any) error {
		return s.host.DeleteBranch(ctx, r, a.User, name, expectedOID)
	})
}

// CreateTag attributes annotated tags to the authenticated caller.
func (s *Service) CreateTag(ctx context.Context, a Scope, repo string, m TagMutation) error {
	return s.write(ctx, a, repo, "git.tag.create", refWrite{tag: true, name: m.Name}, func(r Repository, _ map[string]any) error {
		m.Tagger = a.commitIdentity()
		return s.host.CreateTag(ctx, r, a.User, m)
	})
}

// DeleteTag requires the tag object itself for annotated tags.
func (s *Service) DeleteTag(ctx context.Context, a Scope, repo, name, expectedOID string) error {
	return s.write(ctx, a, repo, "git.tag.delete", refWrite{tag: true, name: name, deleting: true, expectedOID: expectedOID}, func(r Repository, _ map[string]any) error {
		return s.host.DeleteTag(ctx, r, a.User, name, expectedOID)
	})
}

// ApplyWebCommit never accepts a client-supplied committer.
func (s *Service) ApplyWebCommit(ctx context.Context, a Scope, repo string, req WebCommitRequest) (WebCommitResult, error) {
	var out WebCommitResult
	err := s.write(ctx, a, repo, "git.web_commit", refWrite{name: req.Branch}, func(r Repository, details map[string]any) error {
		req.Committer = a.commitIdentity()
		req.Author = req.Committer
		var err error
		out, err = s.host.ApplyWebCommit(ctx, r, a.User, req)
		if err == nil {
			details["commitOid"], details["fileCount"] = out.CommitOID, len(req.Operations)
		}
		return err
	})
	return out, err
}

// CherryPick preserves the original author and attributes the replay to the current member.
func (s *Service) CherryPick(ctx context.Context, a Scope, repo string, req CherryPickRequest) (CherryPickResult, error) {
	var out CherryPickResult
	err := s.write(ctx, a, repo, "git.cherry_pick", refWrite{name: req.TargetBranch}, func(r Repository, details map[string]any) error {
		req.Committer = a.commitIdentity()
		var err error
		out, err = s.host.CherryPick(ctx, r, a.User, req)
		if err == nil {
			details["commitOid"], details["sourceCommitOid"] = out.NewCommitOID, out.SourceCommitOID
		}
		return err
	})
	return out, err
}

// Read-only replication affects ref mutations, not repository administration or cloning.
func (s *Service) writableRefs(ctx context.Context, r Repository) error {
	if err := r.writable(); err != nil {
		return err
	}
	locked, err := s.store.HasPullMirror(ctx, r)
	if err != nil {
		return err
	}
	if locked {
		return PullMirrorReadOnly()
	}
	return nil
}
