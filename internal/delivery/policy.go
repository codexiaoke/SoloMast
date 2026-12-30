package delivery

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
)

// RepositoryAction separates permissions that can be granted independently.
type RepositoryAction string

const (
	// ActionRead permits browsing and fetching visible history.
	ActionRead RepositoryAction = "read"
	// ActionWrite permits changes to refs subject to branch protection.
	ActionWrite RepositoryAction = "write"
	// ActionContribute permits proposing changes without direct write access.
	ActionContribute RepositoryAction = "contribute"
	// ActionReview permits reviewing proposed changes.
	ActionReview RepositoryAction = "review"
	// ActionMerge permits integrating approved pull requests.
	ActionMerge RepositoryAction = "merge"
	// ActionRelease permits publishing releases.
	ActionRelease RepositoryAction = "release"
	// ActionAdmin permits repository administration, including unarchiving.
	ActionAdmin RepositoryAction = "admin"
	// ActionPublish permits exposing the repository publicly.
	ActionPublish RepositoryAction = "publish"
)

// RepositoryRole is a preset to which a grant can add individual actions.
type RepositoryRole string

const (
	// RoleViewer grants read access only.
	RoleViewer RepositoryRole = "viewer"
	// RoleContributor adds proposals without direct writes.
	RoleContributor RepositoryRole = "contributor"
	// RoleDeveloper adds direct writes and reviews.
	RoleDeveloper RepositoryRole = "developer"
	// RoleMaintainer adds merging and releases.
	RoleMaintainer RepositoryRole = "maintainer"
	// RoleAdmin adds administration and public visibility changes.
	RoleAdmin RepositoryRole = "admin"
)

// GrantSourceKind distinguishes independent reasons for access.
type GrantSourceKind string

const (
	// GrantOwner derives exclusively from the current repository owner.
	GrantOwner GrantSourceKind = "owner"
	// GrantDirect survives removal of project memberships.
	GrantDirect GrantSourceKind = "direct"
	// GrantProject requires a confirmed project identified by SourceID.
	GrantProject GrantSourceKind = "project"
)

// RepositoryGrant scopes one revocable authorization to a principal and repository.
type RepositoryGrant struct {
	ID, WorkspaceID, RepositoryID, UserID string
	SourceKind                            GrantSourceKind
	SourceID                              string
	Role                                  RepositoryRole
	ExtraActions                          []RepositoryAction
	ExpiresAt, RevokedAt                  *time.Time
}

func (g RepositoryGrant) activeFor(now time.Time, repo Repository, userID string) bool {
	if g.WorkspaceID != repo.WorkspaceID || g.RepositoryID != repo.ID || g.UserID != userID ||
		g.RevokedAt != nil || g.ExpiresAt != nil && !now.Before(*g.ExpiresAt) {
		return false
	}
	// Old ownership records must not restore access after a transfer.
	return g.SourceKind == GrantDirect || g.SourceKind == GrantProject && g.SourceID != ""
}

// EffectivePermissions contains only allowed actions. Missing actions are denied.
type EffectivePermissions map[RepositoryAction]bool

// ComputeEffectivePermissions unions independent grants before applying repository restrictions.
func ComputeEffectivePermissions(now time.Time, repo Repository, userID string, grants []RepositoryGrant) EffectivePermissions {
	perms := EffectivePermissions{}
	if userID == "" || repo.ID == "" || repo.WorkspaceID == "" || repo.DeletedAt != nil {
		return perms
	}
	roleActions := map[RepositoryRole][]RepositoryAction{
		"":              {},
		RoleViewer:      {ActionRead},
		RoleContributor: {ActionRead, ActionContribute},
		RoleDeveloper:   {ActionRead, ActionContribute, ActionWrite, ActionReview},
		RoleMaintainer:  {ActionRead, ActionContribute, ActionWrite, ActionReview, ActionMerge, ActionRelease},
		RoleAdmin:       {ActionRead, ActionContribute, ActionWrite, ActionReview, ActionMerge, ActionRelease, ActionAdmin, ActionPublish},
	}

	if repo.OwnerID == userID {
		for _, action := range roleActions[RoleAdmin] {
			perms[action] = true
		}
	} else {
		for _, grant := range grants {
			actions, valid := roleActions[grant.Role]
			if !valid || !grant.activeFor(now, repo, userID) {
				continue
			}
			for _, action := range actions {
				perms[action] = true
			}
			for _, action := range grant.ExtraActions {
				if slices.Contains(roleActions[RoleAdmin], action) {
					perms[action] = true
				}
			}
		}
	}
	if repo.ArchivedAt != nil {
		for action := range perms {
			if action != ActionRead && action != ActionAdmin {
				delete(perms, action)
			}
		}
	}
	return perms
}

// IntersectCredential narrows a snapshot without granting read access or changing the original.
func IntersectCredential(perms EffectivePermissions, writable bool) EffectivePermissions {
	if writable {
		return maps.Clone(perms)
	}
	if perms[ActionRead] {
		return EffectivePermissions{ActionRead: true}
	}
	return EffectivePermissions{}
}

// ProtectionRule applies alongside every other rule matching the target branch.
type ProtectionRule struct {
	ID, Pattern                                         string
	DenyForcePush, DenyDelete, RequirePullRequest       bool
	RequiredApprovals                                   int
	DismissStaleApprovals, DisallowSelfApproval         bool
	RequireConversationResolution, RequireLinearHistory bool
	RequiredChecks, BypassUserIDs                       []string
}

// Only the two wildcard forms have special meaning. Go's regexp engine runs
// in linear time in the branch length, even for overlapping wildcard runs.
var branchWildcards = strings.NewReplacer(`\*\*`, `.*`, `\*`, `[^/]*`)

func branchName(branch string) string {
	name, full := strings.CutPrefix(branch, "refs/heads/")
	if !full && strings.HasPrefix(branch, "refs/") || name == "" || strings.HasPrefix(name, "/") ||
		strings.HasSuffix(name, "/") || strings.Contains(name, "//") || strings.ContainsAny(name, "\x00\r\n") {
		return ""
	}
	return name
}

// MatchBranchPattern matches a complete short branch name or a heads ref, never a tag.
func MatchBranchPattern(pattern, branch string) bool {
	name := branchName(branch)
	if name == "" || pattern == "" {
		return false
	}
	if !strings.Contains(pattern, "*") {
		return pattern == name
	}
	var expr strings.Builder
	expr.WriteString(`\A`)
	for part := range strings.SplitAfterSeq(pattern, "/") {
		// Only a complete globstar segment can omit the following separator.
		if part == "**/" {
			expr.WriteString(`(?:[^/]+/)*`)
		} else {
			expr.WriteString(branchWildcards.Replace(regexp.QuoteMeta(part)))
		}
	}
	expr.WriteString(`\z`)
	ok, err := regexp.MatchString(expr.String(), name)
	return err == nil && ok
}

// DirectRefChangeInput describes the proposed update after Git has checked ancestry.
type DirectRefChangeInput struct {
	Branch, DefaultBranch, UserID string
	Delete, ForcePush             bool
}

// PolicyViolation identifies one unmet condition. Intrinsic gates have no rule ID.
type PolicyViolation struct {
	Code, RuleID, Message string
}

// PolicyDecision retains all blockers so the caller can explain a rejected change.
type PolicyDecision struct {
	Allowed    bool
	Violations []PolicyViolation
}

func (d *PolicyDecision) deny(code, ruleID, message string) {
	d.Violations = append(d.Violations, PolicyViolation{Code: code, RuleID: ruleID, Message: message})
	d.Allowed = false
}

// EvaluateDirectRefChange allows a PR bypass only if every matching rule grants it.
func EvaluateDirectRefChange(rules []ProtectionRule, input DirectRefChangeInput) PolicyDecision {
	decision := PolicyDecision{Allowed: true}
	name := branchName(input.Branch)
	if name == "" {
		decision.deny("INVALID_BRANCH", "", "A target branch is required.")
		return decision
	}
	if input.Delete && name == branchName(input.DefaultBranch) {
		decision.deny("PROTECTED_DEFAULT_BRANCH", "", "The default branch cannot be deleted.")
	}
	var required []string
	bypass := input.UserID != ""
	for _, rule := range rules {
		if !MatchBranchPattern(rule.Pattern, input.Branch) {
			continue
		}
		if input.Delete && rule.DenyDelete {
			decision.deny("DELETE_DENIED", rule.ID, "Branch deletion is prohibited.")
		}
		if input.ForcePush && rule.DenyForcePush {
			decision.deny("FORCE_PUSH_DENIED", rule.ID, "Non-fast-forward updates are prohibited.")
		}
		if rule.RequirePullRequest {
			required = append(required, rule.ID)
		}
		bypass = bypass && slices.Contains(rule.BypassUserIDs, input.UserID)
	}
	if !bypass {
		for _, ruleID := range required {
			decision.deny("PULL_REQUEST_REQUIRED", ruleID, "Submit changes through a pull request.")
		}
	}
	return decision
}

// PRReview binds an effective review to the revision the reviewer saw.
type PRReview struct {
	ReviewerID, HeadOID, State string
	Dismissed                  bool
}

// PRCheck is a named result for one exact source revision.
type PRCheck struct {
	Name, HeadOID, Status string
}

// PRMergePolicyInput carries the current version and its independently verified review facts.
type PRMergePolicyInput struct {
	TargetBranch, HeadOID, AuthorID, State string
	Draft, Mergeable                       bool
	Strategy                               MergeStrategy
	UnresolvedThreads                      int
	Reviews                                []PRReview
	Checks                                 []PRCheck
	// Self-approval needs explicit opt-in and cannot override a branch prohibition.
	AllowSelfApproval bool
}

// EvaluatePullRequestMerge checks the proposed strategy and all gates against the same head.
func EvaluatePullRequestMerge(rules []ProtectionRule, input PRMergePolicyInput) PolicyDecision {
	d := PolicyDecision{Allowed: true}
	if branchName(input.TargetBranch) == "" || input.HeadOID == "" {
		d.deny("INVALID_REVISION", "", "The target branch and reviewed head are required.")
	}
	if input.Draft || input.State == "draft" {
		d.deny("DRAFT", "", "Mark the pull request ready for review.")
	} else if input.State != "open" {
		d.deny("NOT_OPEN", "", "The pull request must be open.")
	}
	if !input.Mergeable {
		d.deny("MERGE_CONFLICT", "", "Resolve merge conflicts before merging.")
	}
	if input.Strategy != MergeCommit && input.Strategy != MergeSquash && input.Strategy != MergeRebase {
		d.deny("INVALID_STRATEGY", "", "Choose a supported merge strategy.")
	}

	passed := make(map[string]bool)
	for _, check := range input.Checks {
		if check.HeadOID == input.HeadOID && check.Name != "" {
			// Conflicting current results cannot establish a successful check.
			previous, seen := passed[check.Name]
			passed[check.Name] = check.Status == "passed" && (!seen || previous)
		}
	}
	var threshold ProtectionRule
	dismissStale, allowSelf := false, input.AllowSelfApproval
	checked := make(map[string]bool)
	for _, rule := range rules {
		if !MatchBranchPattern(rule.Pattern, input.TargetBranch) {
			continue
		}
		if rule.RequiredApprovals < 0 {
			d.deny("INVALID_APPROVAL_COUNT", rule.ID, "Required approvals cannot be negative.")
		}
		if rule.RequiredApprovals > threshold.RequiredApprovals {
			threshold = rule
		}
		dismissStale = dismissStale || rule.DismissStaleApprovals
		allowSelf = allowSelf && !rule.DisallowSelfApproval
		if rule.RequireConversationResolution && input.UnresolvedThreads > 0 {
			d.deny("UNRESOLVED_THREADS", rule.ID, "Resolve outstanding review threads.")
		}
		if rule.RequireLinearHistory && input.Strategy == MergeCommit {
			d.deny("LINEAR_HISTORY_REQUIRED", rule.ID, "Use squash or rebase to preserve linear history.")
		}
		for _, name := range rule.RequiredChecks {
			if !checked[name] && !passed[name] {
				d.deny("CHECK_REQUIRED", rule.ID, fmt.Sprintf("Check %q must pass on the current head.", name))
			}
			checked[name] = true
		}
	}

	approved := make(map[string]bool)
	changesRequested := false
	for _, review := range input.Reviews {
		if review.Dismissed || review.ReviewerID == "" || review.HeadOID == "" {
			continue
		}
		current := review.HeadOID == input.HeadOID
		if current && review.State == "changes_requested" {
			changesRequested = true
		}
		if review.State == "approved" && (current || !dismissStale) &&
			(allowSelf || input.AuthorID != "" && review.ReviewerID != input.AuthorID) {
			approved[review.ReviewerID] = true
		}
	}
	if changesRequested {
		d.deny("CHANGES_REQUESTED", "", "A reviewer requested changes on the current head.")
	}
	if len(approved) < threshold.RequiredApprovals {
		d.deny("APPROVALS_REQUIRED", threshold.ID, fmt.Sprintf("Received %d of %d required approvals.", len(approved), threshold.RequiredApprovals))
	}
	return d
}
