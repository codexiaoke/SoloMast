//go:build linux || darwin

package httpapi_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/id"
)

type pullFixture struct {
	gitFixture
	stop                                              func()
	owner, dev, reviewer                              *browsePanel
	ownerID, devID, reviewerID, ws, repo, path, pulls string
}

func startPullFixture(t *testing.T) pullFixture {
	t.Helper()
	f := pullFixture{gitFixture: newGitFixture(t)}
	f.stop = f.start()
	f.owner = &browsePanel{handler: f.panel()}
	const password = "example-pull-password-2026!"
	var boot generated.BootstrapResponse
	rec := f.owner.call(t, "POST", "/api/v1/auth/bootstrap", map[string]string{"username": "founder", "password": password, "workspaceName": "Reviews"}, 201, &boot)
	f.owner.cookies = rec.Result().Cookies()
	f.ws, f.ownerID = boot.DefaultWorkspace.Id, boot.User.Id
	base := "/api/v1/workspaces/" + f.ws + "/repositories"
	var repo generated.GitRepository
	f.owner.call(t, "POST", base, map[string]any{"name": "code", "initReadme": true}, 201, &repo)
	f.repo, f.path = repo.Id, base+"/"+repo.Id
	f.pulls = f.path + "/pull-requests"
	member := func(name, role string, actions ...string) (*browsePanel, string) {
		user := id.NewUser().String()
		if _, err := f.pool.Exec(t.Context(), `INSERT INTO access.users (id,username,password_hash,role)
            SELECT $1,$2,password_hash,'member' FROM access.users WHERE id=$3`, user, name, boot.User.Id); err != nil {
			t.Fatal(err)
		}
		if _, err := f.pool.Exec(t.Context(), `INSERT INTO access.workspace_members (workspace_id,user_id,role) VALUES ($1,$2,'member')`, f.ws, user); err != nil {
			t.Fatal(err)
		}
		panel := &browsePanel{handler: f.owner.handler}
		panel.cookies = panel.call(t, "POST", "/api/v1/auth/login", map[string]string{"username": name, "password": password}, 200, nil).Result().Cookies()
		panel.call(t, "GET", f.pulls, nil, 404, nil)
		f.owner.call(t, "POST", f.path+"/grants", map[string]any{"userId": user, "role": role, "extraActions": actions}, 201, nil)
		return panel, user
	}
	f.dev, f.devID = member("developer", "developer")
	f.reviewer, f.reviewerID = member("reviewer", "viewer", "review")
	return f
}

func (f pullFixture) readme(t *testing.T) generated.GitBlob {
	t.Helper()
	var blob generated.GitBlob
	f.dev.call(t, "GET", f.path+"/blobs?ref=main&path=README.md", nil, 200, &blob)
	return blob
}

func (f pullFixture) edit(t *testing.T, branch, head, body string) string {
	t.Helper()
	var result generated.GitWebCommitResult
	f.dev.call(t, "POST", f.path+"/commits", map[string]any{"branch": branch, "expectedHeadOid": head, "message": "edit " + branch,
		"operations": []map[string]string{{"kind": "update", "path": "README.md", "content": body}}}, 201, &result)
	return result.CommitOid
}

func (f pullFixture) create(t *testing.T, branch string, draft bool, changes ...string) generated.GitPullRequest {
	t.Helper()
	base := f.readme(t).CommitOid
	f.dev.call(t, "POST", f.path+"/branches", map[string]string{"name": branch, "startRef": "main"}, 204, nil)
	head := base
	for _, change := range changes {
		head = f.edit(t, branch, head, change)
	}
	var p generated.GitPullRequest
	f.dev.call(t, "POST", f.pulls, map[string]any{"title": "Review " + branch, "sourceBranch": branch, "targetBranch": "main", "draft": draft}, 201, &p)
	if p.AuthorId != f.devID || !id.ValidPullRequest(p.Id) || !id.ValidPullRevision(p.CurrentRevisionId) || p.BaseOid != base || p.MergeBaseOid != base || p.HeadOid != head {
		t.Fatalf("incorrect initial revision: %+v", p)
	}
	return p
}

func (f pullFixture) url(p generated.GitPullRequest) string {
	return fmt.Sprintf("%s/%d", f.pulls, p.Number)
}

func (f pullFixture) approve(t *testing.T, p generated.GitPullRequest) {
	t.Helper()
	url := f.url(p)
	var v generated.GitPRReview
	f.reviewer.call(t, "POST", url+"/reviews", map[string]string{"state": "approved", "expectedHeadOid": p.HeadOid}, 201, &v)
	if !id.ValidPRReview(v.Id) || v.ReviewerId != f.reviewerID || v.RevisionId != p.CurrentRevisionId || v.HeadOid != p.HeadOid {
		t.Fatalf("review: %+v", v)
	}
	report := map[string]string{"name": "ci/test", "headOid": p.HeadOid, "status": "pending", "detailsUrl": "https://ci.example.test/1"}
	var pending, passed generated.GitPRCheck
	f.owner.call(t, "PUT", url+"/checks", report, 200, &pending)
	report["status"] = "passed"
	f.owner.call(t, "PUT", url+"/checks", report, 200, &passed)
	if !id.ValidPRCheck(passed.Id) || pending.Id != passed.Id || passed.Status != "passed" {
		t.Fatalf("checks: %+v %+v", pending, passed)
	}
}

func (f pullFixture) gates(t *testing.T, p generated.GitPullRequest, strategy string, want ...string) {
	t.Helper()
	var check generated.GitPullMergeability
	f.dev.call(t, "GET", f.url(p)+"/mergeability?strategy="+strategy, nil, 200, &check)
	var got []string
	for _, v := range check.PolicyDecision.Violations {
		got = append(got, v.Code)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !cmp.Equal(got, want) || check.HeadOid != p.HeadOid || check.BaseOid != p.BaseOid || check.Mergeable != (len(want) == 0) || check.Mergeable != check.PolicyDecision.Allowed {
		t.Fatalf("want gates %v, got %+v", want, check)
	}
}

func mergeBody(p generated.GitPullRequest, strategy string) map[string]any {
	return map[string]any{"strategy": strategy, "expectedHeadOid": p.HeadOid, "expectedBaseOid": p.BaseOid, "deleteSourceBranch": true}
}

func (f pullFixture) merge(t *testing.T, p generated.GitPullRequest, strategy string, deleted bool) generated.GitPullRequest {
	t.Helper()
	f.gates(t, p, strategy)
	var out generated.GitPullMergeResult
	f.owner.call(t, "POST", f.url(p)+"/merge", mergeBody(p, strategy), 200, &out)
	m := out.PullRequest
	if m.State != "merged" || out.SourceBranchDeleted != deleted || m.MergeStrategy == nil || string(*m.MergeStrategy) != strategy || m.MergeCommitOid == nil ||
		*m.MergeCommitOid != f.readme(t).CommitOid || m.MergedBy == nil || *m.MergedBy != f.ownerID || m.MergedAt == nil {
		t.Fatalf("merge %s: %+v", strategy, out)
	}
	var refs generated.GitBranchList
	f.owner.call(t, "GET", f.path+"/branches", nil, 200, &refs)
	if slices.ContainsFunc(refs.Items, func(b generated.GitBranch) bool { return b.Name == p.SourceBranch }) == deleted {
		t.Fatalf("unexpected branches: %+v", refs)
	}
	var detail generated.GitCommitDetail
	f.owner.call(t, "GET", f.path+"/commits/"+*m.MergeCommitOid, nil, 200, &detail)
	if strategy == "merge" && !cmp.Equal(detail.Commit.Parents, []string{p.BaseOid, p.HeadOid}) || strategy != "merge" && len(detail.Commit.Parents) != 1 {
		t.Fatalf("wrong parents for %s: %v", strategy, detail.Commit.Parents)
	}
	return m
}

func pullConflict(t *testing.T, panel *browsePanel, url string, body any, want string) {
	t.Helper()
	var problem generated.ErrorResponse
	panel.call(t, "POST", url, body, 409, &problem)
	if problem.Code != want {
		t.Fatalf("%s: want %s, got %+v", url, want, problem)
	}
}

func TestGitPullRequests(t *testing.T) {
	f := startPullFixture(t)
	defer f.stop()
	f.owner.call(t, "POST", f.path+"/protection-rules", map[string]any{"pattern": "main", "requirePullRequest": true,
		"requiredApprovals": 1, "disallowSelfApproval": true, "dismissStaleApprovals": true, "requireConversationResolution": true, "requiredChecks": []string{"ci/test"}}, 201, nil)
	before := f.readme(t)
	p := f.create(t, "feature/first", true, "first version\n")
	if p.Number != 1 || p.State != "draft" {
		t.Fatal(p)
	}
	url := f.url(p)
	f.gates(t, p, "merge", "DRAFT", "APPROVALS_REQUIRED", "CHECK_REQUIRED")
	f.reviewer.call(t, "PATCH", url, map[string]string{"state": "open"}, 403, nil)
	f.dev.call(t, "PATCH", url, map[string]any{"reviewerIds": []string{id.NewUser().String()}}, 400, nil)
	f.dev.call(t, "PATCH", url, map[string]any{"state": "open", "reviewerIds": []string{f.reviewerID}, "title": "First", "description": "change"}, 200, &p)
	if p.State != "open" || p.Title != "First" || !cmp.Equal(p.ReviewerIds, []string{f.reviewerID}) {
		t.Fatal(p)
	}
	pullConflict(t, f.dev, f.pulls, map[string]string{"sourceBranch": p.SourceBranch, "targetBranch": "main", "title": "Duplicate"}, "PULL_REQUEST_EXISTS")
	for _, state := range []string{"approved", "changes_requested"} {
		for _, body := range []map[string]string{{"state": state}, {"state": state, "expectedHeadOid": ""}, {"state": state, "expectedHeadOid": p.HeadOid[:12]}, {"state": state, "expectedHeadOid": strings.Repeat("0", 40)}} {
			var problem generated.ErrorResponse
			f.reviewer.call(t, "POST", url+"/reviews", body, 400, &problem)
			if problem.Code != "INVALID_PULL_REQUEST" {
				t.Fatal(problem)
			}
		}
	}
	f.reviewer.call(t, "POST", url+"/reviews", map[string]string{"state": "commented", "body": "Reviewing"}, 201, nil)
	f.dev.call(t, "POST", url+"/reviews", map[string]string{"state": "approved", "expectedHeadOid": p.HeadOid}, 201, nil)
	f.dev.call(t, "POST", url+"/merge", mergeBody(p, "merge"), 403, nil)
	f.gates(t, p, "merge", "APPROVALS_REQUIRED", "CHECK_REQUIRED")
	var thread generated.GitPRThread
	f.reviewer.call(t, "POST", url+"/threads", map[string]any{"body": "fix this", "path": "README.md", "side": "right", "line": 1, "expectedHeadOid": p.HeadOid}, 201, &thread)
	if !id.ValidPRThread(thread.Id) || len(thread.Comments) != 1 || !id.ValidPRComment(thread.Comments[0].Id) || thread.RevisionId != p.CurrentRevisionId {
		t.Fatal(thread)
	}
	f.dev.call(t, "POST", url+"/threads/"+thread.Id+"/comments", map[string]string{"body": "will fix"}, 201, nil)
	f.gates(t, p, "merge", "APPROVALS_REQUIRED", "CHECK_REQUIRED", "UNRESOLVED_THREADS")
	pullConflict(t, f.owner, url+"/merge", mergeBody(p, "merge"), "PR_MERGE_BLOCKED")
	bad := map[string]string{"headOid": p.HeadOid, "name": "ci/test", "status": "passed", "detailsUrl": "javascript:alert(1)"}
	f.owner.call(t, "PUT", url+"/checks", bad, 400, nil)
	f.reviewer.call(t, "PUT", url+"/checks", bad, 403, nil)
	f.approve(t, p)
	f.gates(t, p, "merge", "UNRESOLVED_THREADS")
	second := f.edit(t, p.SourceBranch, p.HeadOid, "second version\n")
	for _, state := range []string{"approved", "changes_requested"} {
		pullConflict(t, f.reviewer, url+"/reviews", map[string]string{"state": state, "expectedHeadOid": p.HeadOid}, "REF_CHANGED")
	}
	var latest generated.GitPullRequest
	f.dev.call(t, "POST", url+"/refresh", nil, 200, &latest)
	if latest.HeadOid != second || latest.CurrentRevisionId == p.CurrentRevisionId {
		t.Fatalf("refresh: %+v", latest)
	}
	f.dev.call(t, "POST", url+"/refresh", nil, 200, nil)
	var old generated.GitComparison
	f.dev.call(t, "GET", url+"/diff?revisionNumber=1&path=README.md", nil, 200, &old)
	if !old.ThreeDot || !strings.Contains(old.Patch, "+first version") || old.HeadOid != p.HeadOid {
		t.Fatalf("history: %+v", old)
	}
	f.gates(t, latest, "merge", "APPROVALS_REQUIRED", "CHECK_REQUIRED", "UNRESOLVED_THREADS")
	pullConflict(t, f.reviewer, url+"/reviews", map[string]string{"state": "approved", "expectedHeadOid": p.HeadOid}, "REF_CHANGED")
	var threads generated.GitPRThreadList
	f.dev.call(t, "GET", url+"/threads", nil, 200, &threads)
	if len(threads.Items) != 1 || !threads.Items[0].Outdated || len(threads.Items[0].Comments) != 2 {
		t.Fatal(threads)
	}
	var detail generated.GitPullRequestDetail
	f.dev.call(t, "GET", url, nil, 200, &detail)
	if detail.CurrentRevision.RevisionNumber != 2 || detail.ReviewSummary.Approved != 0 || detail.UnresolvedThreads != 1 || len(detail.Checks) != 0 {
		t.Fatal(detail)
	}
	f.approve(t, latest)
	f.reviewer.call(t, "POST", url+"/threads/"+thread.Id+"/resolve", map[string]bool{"resolved": true}, 204, nil)
	pullConflict(t, f.owner, url+"/merge", mergeBody(p, "merge"), "REF_CHANGED")
	f.merge(t, latest, "merge", true)
	if f.readme(t).Content != "second version\n" {
		t.Fatal("merge did not publish the reviewed content")
	}
	pullConflict(t, f.owner, url+"/revert", map[string]bool{"createPullRequest": false}, "PULL_REQUEST_REQUIRED")
	var reverted generated.GitPullRevertResult
	f.owner.call(t, "POST", url+"/revert", map[string]bool{"createPullRequest": true}, 200, &reverted)
	inv := reverted.PullRequest
	if inv == nil || inv.Number != 2 || inv.SourceBranch != reverted.Result.Branch || inv.HeadOid != reverted.Result.NewCommitOid || inv.TargetBranch != "main" {
		t.Fatal(reverted)
	}
	f.approve(t, *inv)
	f.merge(t, *inv, "squash", true)
	if got := f.readme(t); got.Content != before.Content || got.Oid != before.Oid {
		t.Fatalf("revert did not restore original: %+v", got)
	}
	rebased := f.create(t, "feature/rebase", false, "part one", "part two")
	f.approve(t, rebased)
	m := f.merge(t, rebased, "rebase", true)
	if len(m.RebasedCommits) != 2 || m.RebasedCommits[1].OldOid != rebased.HeadOid || m.RebasedCommits[1].NewOid != *m.MergeCommitOid {
		t.Fatal(m)
	}
	pullConflict(t, f.owner, f.url(m)+"/revert", map[string]bool{"createPullRequest": true}, "REVERT_MULTI_COMMIT_UNSUPPORTED")
	f.verifyPublicPull(t)
	assertGitActor(t, f.gitFixture, f.ws, f.repo, f.devID, "git.pr.create")
	assertGitActor(t, f.gitFixture, f.ws, f.repo, f.reviewerID, "git.pr.review.submit")
	assertGitActor(t, f.gitFixture, f.ws, f.repo, f.ownerID, "git.pr.merge")
	assertGitActor(t, f.gitFixture, f.ws, f.repo, f.ownerID, "git.pr.revert")
}

func (f pullFixture) verifyPublicPull(t *testing.T) {
	t.Helper()
	draft := f.create(t, "secret-draft", true, "Secret Draft Title")
	draftPath := fmt.Sprintf("/%d", draft.Number)
	public := "/api/v1/public/repositories/" + f.ws + "/code/pull-requests"
	links := []string{"", "/1", "/1/diff?path=README.md", "/1/threads", "/1/reviews"}
	f.owner.call(t, "PATCH", f.path, map[string]any{"visibility": "public", "confirmPublicHistory": true}, 200, nil)
	for i, suffix := range links {
		rec := doJSON(t, f.owner.handler, "GET", public+suffix, nil, nil)
		body := rec.Body.String()
		if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" || !strings.Contains(body, []string{"First", "First", "second version", "fix this", "approved"}[i]) {
			t.Fatalf("anonymous read %s: %d %s", suffix, rec.Code, body)
		}
		if strings.Contains(body, "Secret Draft Title") {
			t.Fatalf("leaked draft pull request in %s: %s", suffix, body)
		}
		for _, secret := range []string{f.ownerID, f.devID, f.reviewerID, "reviewerIds", "detailsUrl", "ci.example.test", "rebasedCommits", "currentRevisionId", "checks"} {
			if strings.Contains(body, secret) {
				t.Fatalf("leaked %s in %s", secret, body)
			}
		}
	}
	var draftList generated.PublicGitPullRequestList
	rec := doJSON(t, f.owner.handler, "GET", public+"?state=draft", nil, nil)
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("public draft filter: %d %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec.Body.Bytes(), &draftList)
	if len(draftList.Items) != 0 {
		t.Fatalf("expected empty public draft list, got %+v", draftList.Items)
	}
	for _, suffix := range []string{draftPath, draftPath + "/diff", draftPath + "/threads", draftPath + "/reviews"} {
		drec := doJSON(t, f.owner.handler, "GET", public+suffix, nil, nil)
		if drec.Code != 404 || drec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("draft PR disclosed on %s: %d %s", suffix, drec.Code, drec.Body.String())
		}
	}
	f.owner.call(t, "PATCH", f.path, map[string]string{"visibility": "private"}, 200, nil)
	f.owner.tip = "second version"
	f.owner.verifyMissing(t, public, links)
}

func TestGitPullLifecycle(t *testing.T) {
	f := startPullFixture(t)
	defer f.stop()
	before := f.readme(t)
	p := f.create(t, "topic", false, "topic")
	url := f.url(p)
	f.dev.call(t, "PATCH", url, map[string]string{"state": "closed"}, 200, nil)
	var other generated.GitPullRequest
	f.dev.call(t, "POST", f.pulls, map[string]string{"title": "replacement", "sourceBranch": p.SourceBranch, "targetBranch": "main"}, 201, &other)
	var problem generated.ErrorResponse
	f.dev.call(t, "PATCH", url, map[string]string{"state": "open"}, 409, &problem)
	if problem.Code != "PULL_REQUEST_EXISTS" {
		t.Fatal(problem)
	}
	f.owner.call(t, "PATCH", f.url(other), map[string]string{"state": "closed"}, 200, nil)
	f.dev.call(t, "DELETE", f.path+"/branches", map[string]string{"name": p.SourceBranch, "expectedOid": p.HeadOid}, 204, nil)
	f.dev.call(t, "PATCH", url, map[string]string{"state": "open"}, 409, nil)
	f.dev.call(t, "POST", f.path+"/branches", map[string]string{"name": p.SourceBranch, "startRef": "main"}, 204, nil)
	f.edit(t, p.SourceBranch, p.BaseOid, "replacement content")
	f.dev.call(t, "PATCH", url, map[string]string{"state": "open"}, 200, &p)
	var list generated.GitPullRequestList
	f.reviewer.call(t, "GET", f.pulls+"?state=open&sourceBranch=topic&targetBranch=main&limit=1&offset=0", nil, 200, &list)
	if len(list.Items) != 1 || list.Items[0].Number != 1 || list.Items[0].CurrentRevisionId != p.CurrentRevisionId {
		t.Fatal(list)
	}
	f.dev.call(t, "DELETE", f.path+"/branches", map[string]string{"name": p.SourceBranch, "expectedOid": p.HeadOid}, 204, nil)
	var missing generated.GitPullRequest
	f.reviewer.call(t, "POST", url+"/refresh", nil, 200, &missing)
	if !missing.SourceMissing || missing.CurrentRevisionId != p.CurrentRevisionId || missing.HeadOid != p.HeadOid {
		t.Fatal(missing)
	}
	f.gates(t, missing, "merge", "SOURCE_MISSING")
	pullConflict(t, f.owner, url+"/merge", mergeBody(missing, "merge"), "REF_CHANGED")
	f.dev.call(t, "POST", f.path+"/branches", map[string]string{"name": p.SourceBranch, "startRef": "main"}, 204, nil)
	head := f.edit(t, p.SourceBranch, p.BaseOid, "ready")
	var diff generated.GitComparison
	f.reviewer.call(t, "GET", url+"/diff", nil, 200, &diff)
	if diff.HeadOid != head {
		t.Fatal(diff)
	}
	f.dev.call(t, "POST", url+"/refresh", nil, 200, &p)
	if p.SourceMissing || p.HeadOid != head {
		t.Fatal(p)
	}
	f.reviewer.call(t, "POST", url+"/threads", map[string]any{"body": "bad", "path": "../file", "side": "left", "line": 1}, 400, nil)
	var thread generated.GitPRThread
	f.reviewer.call(t, "POST", url+"/threads", map[string]string{"body": "general"}, 201, &thread)
	f.dev.call(t, "POST", url+"/threads/"+thread.Id+"/resolve", map[string]bool{}, 400, nil)
	for _, resolved := range []bool{true, false} {
		f.dev.call(t, "POST", url+"/threads/"+thread.Id+"/resolve", map[string]bool{"resolved": resolved}, 204, nil)
		var threads generated.GitPRThreadList
		f.reviewer.call(t, "GET", url+"/threads", nil, 200, &threads)
		if len(threads.Items) != 1 || (threads.Items[0].ResolvedAt != nil) != resolved {
			t.Fatal(threads)
		}
	}
	var review generated.GitPRReview
	f.reviewer.call(t, "POST", url+"/reviews", map[string]string{"state": "changes_requested", "body": "needs work", "expectedHeadOid": p.HeadOid}, 201, &review)
	f.gates(t, p, "squash", "CHANGES_REQUESTED")
	dismiss := url + "/reviews/" + review.Id + "/dismiss"
	f.dev.call(t, "POST", dismiss, nil, 404, nil)
	f.reviewer.call(t, "POST", dismiss, nil, 204, nil)
	var reviews generated.GitPRReviewList
	f.dev.call(t, "GET", url+"/reviews", nil, 200, &reviews)
	if len(reviews.Items) != 1 || reviews.Items[0].DismissedAt == nil || *reviews.Items[0].DismissedBy != f.reviewerID {
		t.Fatal(reviews)
	}
	f.owner.call(t, "POST", f.path+"/protection-rules", map[string]any{"pattern": "main", "requireLinearHistory": true}, 201, nil)
	f.owner.call(t, "POST", f.path+"/protection-rules", map[string]any{"pattern": "topic", "denyDelete": true}, 201, nil)
	f.gates(t, p, "merge", "LINEAR_HISTORY_REQUIRED")
	m := f.merge(t, p, "squash", false)
	var result generated.GitPullRevertResult
	f.owner.call(t, "POST", url+"/revert", map[string]any{"createPullRequest": false, "expectedHeadOid": *m.MergeCommitOid}, 200, &result)
	if result.PullRequest != nil || result.Result.Branch != "main" || f.readme(t).Oid != before.Oid {
		t.Fatal(result)
	}
	single := f.create(t, "single", false, "one change")
	f.merge(t, single, "rebase", true)
	f.owner.call(t, "POST", f.url(single)+"/revert", map[string]bool{"createPullRequest": false}, 200, nil)
	if f.readme(t).Oid != before.Oid {
		t.Fatal("single rebase revert changed the original blob")
	}
	conflict := f.create(t, "conflict", false, "source change")
	newBase := f.edit(t, "main", conflict.BaseOid, "target change")
	pullConflict(t, f.owner, f.url(conflict)+"/merge", mergeBody(conflict, "squash"), "REF_CHANGED")
	var check generated.GitPullMergeability
	f.owner.call(t, "GET", f.url(conflict)+"/mergeability?strategy=squash", nil, 200, &check)
	if check.Mergeable || check.BaseOid != newBase || !cmp.Equal(check.ConflictFiles, []string{"README.md"}) {
		t.Fatal(check)
	}
	conflict.BaseOid = newBase
	pullConflict(t, f.owner, f.url(conflict)+"/merge", mergeBody(conflict, "squash"), "PR_MERGE_BLOCKED")
	var d generated.GitPullRequestDetail
	f.owner.call(t, "GET", f.url(conflict), nil, 200, &d)
	if d.State != "open" || d.CurrentRevision.RevisionNumber != 2 || f.readme(t).CommitOid != newBase {
		t.Fatal(d)
	}
}
