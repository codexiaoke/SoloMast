package delivery

import (
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestComputeEffectivePermissions(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	before, after := now.Add(-time.Nanosecond), now.Add(time.Nanosecond)
	repo := Repository{ID: "repo", WorkspaceID: "ws", OwnerID: "owner", State: "ready"}
	archived, deleted := repo, repo
	archived.ArchivedAt, deleted.DeletedAt = &now, &now
	direct := RepositoryGrant{ID: "one", WorkspaceID: "ws", RepositoryID: "repo", UserID: "user",
		SourceKind: GrantDirect, Role: RoleViewer, ExtraActions: []RepositoryAction{ActionRelease, "unknown"}, ExpiresAt: &after}
	project := RepositoryGrant{ID: "two", WorkspaceID: "ws", RepositoryID: "repo", UserID: "user",
		SourceKind: GrantProject, SourceID: "project", Role: RoleDeveloper}
	change := func(g RepositoryGrant, edit func(*RepositoryGrant)) RepositoryGrant {
		edit(&g)
		return g
	}
	role := func(role RepositoryRole) []RepositoryGrant {
		g := direct
		g.Role, g.ExtraActions = role, nil
		return []RepositoryGrant{g}
	}
	invalid := []RepositoryGrant{
		change(direct, func(g *RepositoryGrant) { g.WorkspaceID = "other" }),
		change(direct, func(g *RepositoryGrant) { g.RepositoryID = "other" }),
		change(direct, func(g *RepositoryGrant) { g.UserID = "other" }),
		change(direct, func(g *RepositoryGrant) { g.SourceKind = GrantOwner }),
		change(direct, func(g *RepositoryGrant) { g.SourceKind = "unknown" }),
		change(direct, func(g *RepositoryGrant) { g.Role = "unknown" }),
		change(project, func(g *RepositoryGrant) { g.SourceID = "" }),
		change(project, func(g *RepositoryGrant) { g.ExpiresAt = &before }),
	}
	revoked := change(project, func(g *RepositoryGrant) { g.RevokedAt = &now })
	expired := change(direct, func(g *RepositoryGrant) { g.ExpiresAt = &now })
	extra := change(direct, func(g *RepositoryGrant) { g.Role = "" })
	const all = "read contribute write review merge release admin publish"
	const dev = "read contribute write review"
	for _, tc := range []struct {
		name   string
		repo   Repository
		user   string
		grants []RepositoryGrant
		want   string
	}{
		{"owner", repo, "owner", nil, all},
		{"anonymous", repo, "", nil, ""},
		{"no grant", repo, "user", nil, ""},
		{"invalid grants", repo, "user", invalid, ""},
		{"viewer", repo, "user", role(RoleViewer), "read"},
		{"contributor", repo, "user", role(RoleContributor), "read contribute"},
		{"developer", repo, "user", role(RoleDeveloper), dev},
		{"maintainer", repo, "user", role(RoleMaintainer), dev + " merge release"},
		{"admin", repo, "user", role(RoleAdmin), all},
		{"actions alone", repo, "user", []RepositoryGrant{extra}, "release"},
		{"union", repo, "user", []RepositoryGrant{direct, project, direct}, dev + " release"},
		{"revoked project", repo, "user", []RepositoryGrant{direct, revoked}, "read release"},
		{"expired direct", repo, "user", []RepositoryGrant{expired, project}, dev},
		{"neither valid", repo, "user", []RepositoryGrant{revoked, expired}, ""},
		{"archived owner", archived, "owner", nil, "read admin"},
		{"archived admin", archived, "user", role(RoleAdmin), "read admin"},
		{"archived developer", archived, "user", []RepositoryGrant{direct, project}, "read"},
		{"deleted owner", deleted, "owner", nil, ""},
		{"deleted admin", deleted, "user", role(RoleAdmin), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := EffectivePermissions{}
			for action := range strings.FieldsSeq(tc.want) {
				want[RepositoryAction(action)] = true
			}
			got := ComputeEffectivePermissions(now, tc.repo, tc.user, tc.grants)
			if diff := cmp.Diff(want, got); diff != "" {
				t.Fatalf("permissions (-want +got)\n%s", diff)
			}
			for _, writable := range []bool{false, true} {
				narrowed := IntersectCredential(got, writable)
				scope := EffectivePermissions{}
				if writable {
					scope = want
				} else if want[ActionRead] {
					scope[ActionRead] = true
				}
				if diff := cmp.Diff(scope, narrowed); diff != "" {
					t.Fatalf("writable=%v (-want +got)\n%s", writable, diff)
				}
				narrowed[ActionWrite] = !got[ActionWrite]
				if !cmp.Equal(got, want) {
					t.Fatal("credential scope changed the original grant")
				}
			}
		})
	}
}

func TestMatchBranchPattern(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		pattern, branch string
		want            bool
	}{
		{"main", "refs/heads/main", true}, {"main", "main", true}, {"main", "Main", false},
		{"main", "main-old", false}, {"main", "topic/main", false}, {"*", "a", true},
		{"*", "a/b", false}, {"release/*", "release/1.0", true}, {"release/*", "release/v1/rc", false},
		{"release/v*.x", "release/v2.x", true}, {"release/v*.x", "release/v2ax", false},
		{"hotfix/**", "hotfix/a/b/c", true}, {"hotfix/**", "hotfix/a", true},
		{"hotfix/**", "hotfix", false}, {"**/main", "main", true}, {"**/main", "a/b/main", true},
		{"a**/z", "a/z", true}, {"a**/z", "az", false}, {"a**/z", "abc/d/z", true},
		{"a/**/z", "a/z", true}, {"a/**/z", "a/x/y/z", true}, {"a/*/z", "a/z", false},
		{"**", "refs/tags/main", false}, {"**", "refs/remotes/a", false}, {"**", "refs/heads/", false},
		{"**", "", false}, {"", "main", false}, {"**", "/main", false}, {"**", "a//b", false},
		{"**", "a/", false}, {"**", "a\nmain", false}, {"功能/*", "refs/heads/功能/一", true},
		{"v1.0+(x)|$*", "v1.0+(x)|$a", true}, {"v1.0+(x)|$*", "v1a00x", false},
		{strings.Repeat("a*", 80) + "z", strings.Repeat("a", 2000), false},
	} {
		if got := MatchBranchPattern(tc.pattern, tc.branch); got != tc.want {
			t.Errorf("%q matching %q = %v, want %v", tc.pattern, tc.branch, got, tc.want)
		}
	}
}

func expectDecision(t *testing.T, decision PolicyDecision, want ...string) {
	t.Helper()
	var got []string
	for _, v := range decision.Violations {
		if v.Message == "" {
			t.Errorf("missing message for %+v", v)
		}
		got = append(got, v.Code+"/"+v.RuleID)
	}
	if diff := cmp.Diff(want, got); diff != "" || decision.Allowed != (len(want) == 0) {
		t.Fatalf("allowed=%v violations (-want +got)\n%s", decision.Allowed, diff)
	}
}

func TestEvaluateDirectRefChange(t *testing.T) {
	t.Parallel()
	rules := []ProtectionRule{
		{ID: "all", Pattern: "**", DenyDelete: true, BypassUserIDs: []string{"ops"}},
		{ID: "exact", Pattern: "release/v1", RequirePullRequest: true, BypassUserIDs: []string{"ops", "dev"}},
		{ID: "release", Pattern: "release/*", DenyForcePush: true, BypassUserIDs: []string{"ops", "dev"}},
		{ID: "main", Pattern: "main", RequirePullRequest: true},
	}
	for _, tc := range []struct {
		name, branch, user string
		remove, force      bool
		want               []string
	}{
		{"empty", "", "ops", false, false, []string{"INVALID_BRANCH/"}},
		{"tag", "refs/tags/main", "ops", false, false, []string{"INVALID_BRANCH/"}},
		{"unprotected", "topic", "dev", false, true, nil},
		{"requires PR", "main", "ops", false, false, []string{"PULL_REQUEST_REQUIRED/main"}},
		{"partial bypass", "release/v1", "dev", false, false, []string{"PULL_REQUEST_REQUIRED/exact"}},
		{"unanimous bypass", "refs/heads/release/v1", "ops", false, false, nil},
		{"force despite bypass", "release/v1", "ops", false, true, []string{"FORCE_PUSH_DENIED/release"}},
		{"delete despite bypass", "release/v1", "ops", true, false, []string{"DELETE_DENIED/all"}},
		{"accumulate", "release/v1", "dev", false, true, []string{"FORCE_PUSH_DENIED/release", "PULL_REQUEST_REQUIRED/exact"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := DirectRefChangeInput{Branch: tc.branch, UserID: tc.user, Delete: tc.remove, ForcePush: tc.force}
			expectDecision(t, EvaluateDirectRefChange(rules, input), tc.want...)
		})
	}
	expectDecision(t, EvaluateDirectRefChange(nil, DirectRefChangeInput{
		Branch: "refs/heads/main", DefaultBranch: "main", Delete: true,
	}), "PROTECTED_DEFAULT_BRANCH/")
}

func TestEvaluatePullRequestMerge(t *testing.T) {
	t.Parallel()
	standard := ProtectionRule{ID: "base", Pattern: "*", RequiredApprovals: 1}
	strict := ProtectionRule{ID: "strict", Pattern: "main", RequiredApprovals: 2, RequiredChecks: []string{"build", "test"}}
	gates := ProtectionRule{ID: "gates", Pattern: "**", RequireLinearHistory: true, RequireConversationResolution: true,
		DismissStaleApprovals: true, DisallowSelfApproval: true, RequiredChecks: []string{"test", "lint"}}
	all := []ProtectionRule{standard, strict, gates, {ID: "other", Pattern: "topic", RequiredApprovals: 5, RequiredChecks: []string{"other"}}}
	a := PRReview{ReviewerID: "a", HeadOID: "new", State: "approved"}
	b := PRReview{ReviewerID: "b", HeadOID: "new", State: "approved"}
	old := PRReview{ReviewerID: "b", HeadOID: "old", State: "approved"}
	self := PRReview{ReviewerID: "author", HeadOID: "new", State: "approved"}
	request := PRReview{ReviewerID: "c", HeadOID: "new", State: "changes_requested"}
	dismissed := request
	dismissed.Dismissed = true
	build := PRCheck{Name: "build", HeadOID: "new", Status: "passed"}
	test := PRCheck{Name: "test", HeadOID: "new", Status: "passed"}
	lint := PRCheck{Name: "lint", HeadOID: "new", Status: "passed"}
	base := []ProtectionRule{standard}
	for _, tc := range []struct {
		name  string
		rules []ProtectionRule
		edit  func(*PRMergePolicyInput)
		want  []string
	}{
		{"all passed", all, nil, nil},
		{"rebase", all, func(p *PRMergePolicyInput) { p.Strategy = MergeRebase }, nil},
		{"merge without linear rule", base, func(p *PRMergePolicyInput) { p.Strategy = MergeCommit }, nil},
		{"unknown strategy", nil, func(p *PRMergePolicyInput) { p.Strategy = "unknown" }, []string{"INVALID_STRATEGY/"}},
		{"draft flag", nil, func(p *PRMergePolicyInput) { p.Draft = true }, []string{"DRAFT/"}},
		{"draft state", nil, func(p *PRMergePolicyInput) { p.State = "draft" }, []string{"DRAFT/"}},
		{"closed", nil, func(p *PRMergePolicyInput) { p.State = "closed" }, []string{"NOT_OPEN/"}},
		{"merged", nil, func(p *PRMergePolicyInput) { p.State = "merged" }, []string{"NOT_OPEN/"}},
		{"unbound", nil, func(p *PRMergePolicyInput) { p.HeadOID = "" }, []string{"INVALID_REVISION/"}},
		{"conflict", nil, func(p *PRMergePolicyInput) { p.Mergeable = false }, []string{"MERGE_CONFLICT/"}},
		{"self by default", base, func(p *PRMergePolicyInput) { p.Reviews = []PRReview{self} }, []string{"APPROVALS_REQUIRED/base"}},
		{"self opt in", base, func(p *PRMergePolicyInput) { p.Reviews = []PRReview{self}; p.AllowSelfApproval = true }, nil},
		{"self rule wins", all, func(p *PRMergePolicyInput) { p.Reviews = []PRReview{a, self}; p.AllowSelfApproval = true }, []string{"APPROVALS_REQUIRED/strict"}},
		{"distinct people", all, func(p *PRMergePolicyInput) { p.Reviews = []PRReview{a, a} }, []string{"APPROVALS_REQUIRED/strict"}},
		{"stale allowed", base, func(p *PRMergePolicyInput) { p.Reviews = []PRReview{old} }, nil},
		{"stale excluded across rules", all, func(p *PRMergePolicyInput) { p.Reviews = []PRReview{a, old} }, []string{"APPROVALS_REQUIRED/strict"}},
		{"invalid reviews", base, func(p *PRMergePolicyInput) {
			p.Reviews = []PRReview{{ReviewerID: "a", State: "approved"}, {HeadOID: "new", State: "approved"},
				{ReviewerID: "b", HeadOID: "new", State: "approved", Dismissed: true}}
		}, []string{"APPROVALS_REQUIRED/base"}},
		{"current request", nil, func(p *PRMergePolicyInput) { p.Reviews = []PRReview{request} }, []string{"CHANGES_REQUESTED/"}},
		{"dismissed and stale requests", all, func(p *PRMergePolicyInput) {
			p.Reviews = []PRReview{a, b, dismissed, {ReviewerID: "c", HeadOID: "old", State: "changes_requested"}}
		}, nil},
		{"unresolved", all, func(p *PRMergePolicyInput) { p.UnresolvedThreads = 1 }, []string{"UNRESOLVED_THREADS/gates"}},
		{"linear", all, func(p *PRMergePolicyInput) { p.Strategy = MergeCommit }, []string{"LINEAR_HISTORY_REQUIRED/gates"}},
		{"invalid threshold", []ProtectionRule{{ID: "bad", Pattern: "*", RequiredApprovals: -1}}, nil, []string{"INVALID_APPROVAL_COUNT/bad"}},
		{"missing shared check", all, func(p *PRMergePolicyInput) { p.Checks = []PRCheck{build, lint} }, []string{"CHECK_REQUIRED/strict"}},
		{"stale check", all, func(p *PRMergePolicyInput) { p.Checks[2].HeadOID = "old" }, []string{"CHECK_REQUIRED/gates"}},
		{"pending", all, func(p *PRMergePolicyInput) { p.Checks[0].Status = "pending" }, []string{"CHECK_REQUIRED/strict"}},
		{"failed", all, func(p *PRMergePolicyInput) { p.Checks[0].Status = "failed" }, []string{"CHECK_REQUIRED/strict"}},
		{"inconsistent", all, func(p *PRMergePolicyInput) {
			p.Checks = append(p.Checks, PRCheck{Name: "test", HeadOID: "new", Status: "failed"}, test)
		}, []string{"CHECK_REQUIRED/strict"}},
		{"independent blockers", all, func(p *PRMergePolicyInput) {
			p.Mergeable, p.UnresolvedThreads, p.Checks, p.Reviews = false, 2, nil, []PRReview{request}
		}, []string{"MERGE_CONFLICT/", "CHECK_REQUIRED/strict", "CHECK_REQUIRED/strict", "UNRESOLVED_THREADS/gates",
			"CHECK_REQUIRED/gates", "CHANGES_REQUESTED/", "APPROVALS_REQUIRED/strict"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := PRMergePolicyInput{TargetBranch: "refs/heads/main", State: "open", HeadOID: "new", AuthorID: "author",
				Mergeable: true, Strategy: MergeSquash, Reviews: []PRReview{a, b}, Checks: []PRCheck{build, test, lint}}
			if tc.edit != nil {
				tc.edit(&input)
			}
			expectDecision(t, EvaluatePullRequestMerge(tc.rules, input), tc.want...)
		})
	}
}
