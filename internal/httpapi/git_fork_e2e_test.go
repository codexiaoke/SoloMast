//go:build linux || darwin

package httpapi_test

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/delivery/gitlocal"
	"solomast/internal/delivery/gitserver"
	deliverypg "solomast/internal/delivery/pgstore"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/id"
)

type afterContributionSnapshot struct {
	*gitlocal.Client
	change func()
}

func (h afterContributionSnapshot) SyncCrossRepoPRSnapshot(ctx context.Context, r delivery.Repository, p delivery.PullRequest) (delivery.MergeCheckResult, error) {
	result, err := h.Client.SyncCrossRepoPRSnapshot(ctx, r, p)
	if err == nil {
		h.change()
	}
	return result, err
}

func TestGitCrossWorkspaceFork(t *testing.T) {
	f := startPullFixture(t)
	defer f.stop()
	// A contributor with no membership on the target cannot rely on any existing grant.
	ws := id.NewWorkspace().String()
	if _, err := f.pool.Exec(t.Context(), "INSERT INTO access.workspaces (id,slug,name,kind) VALUES ($1,'upstream','Upstream','team')", ws); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(t.Context(), "INSERT INTO access.workspace_members (workspace_id,user_id,role) VALUES ($1,$2,'owner')", ws, f.ownerID); err != nil {
		t.Fatal(err)
	}
	var upstream generated.GitRepository
	repos := "/api/v1/workspaces/" + ws + "/repositories"
	f.owner.call(t, "POST", repos, map[string]any{"name": "library", "initReadme": true}, 201, &upstream)
	target := repos + "/" + upstream.Id
	public := "/api/v1/public/repositories/" + ws + "/library"
	f.owner.call(t, "PATCH", target, map[string]any{"visibility": "public", "confirmPublicHistory": true}, 200, nil)
	f.dev.call(t, "POST", target+"/forks", map[string]string{"name": "unwritable"}, 403, nil)
	var fork generated.GitRepository
	body := map[string]string{"targetWorkspaceId": f.ws, "name": "my-fork"}
	f.dev.call(t, "POST", target+"/forks", body, 201, &fork)
	if fork.WorkspaceId != f.ws || fork.ForkParentRepositoryId == nil || *fork.ForkParentRepositoryId != upstream.Id || fork.Visibility != "private" ||
		fork.ForkParentWorkspaceId == nil || *fork.ForkParentWorkspaceId != ws || fork.ForkPrivateUpstream == nil || *fork.ForkPrivateUpstream {
		t.Fatal(fork)
	}
	var retry generated.GitRepository
	f.dev.call(t, "POST", target+"/forks", body, 201, &retry)
	if retry.Id != fork.Id {
		t.Fatal("retry replaced fork")
	}
	var list generated.GitRepositoryList
	f.dev.call(t, "GET", target+"/forks", nil, 200, &list)
	if len(list.Items) != 1 || list.Items[0].Id != fork.Id {
		t.Fatal(list)
	}
	f.owner.call(t, "GET", target+"/forks", nil, 200, &list)
	if len(list.Items) != 0 {
		t.Fatal("private fork leaked to upstream owner")
	}
	f.path = "/api/v1/workspaces/" + f.ws + "/repositories/" + fork.Id
	f.pulls = target + "/pull-requests"
	f.owner.call(t, "GET", f.path, nil, 404, nil)
	f.dev.call(t, "POST", target+"/branches", map[string]string{"name": "unauthorized"}, 403, nil)
	f.owner.call(t, "POST", target+"/protection-rules", map[string]any{"pattern": "main", "requirePullRequest": true, "requiredApprovals": 1, "dismissStaleApprovals": true}, 201, nil)
	base := f.readme(t).CommitOid
	for _, branch := range []string{"topic", "secret-draft"} {
		f.dev.call(t, "POST", f.path+"/branches", map[string]string{"name": branch, "startRef": "main"}, 204, nil)
	}
	secret := f.edit(t, "secret-draft", base, "never publish this draft")
	head := f.edit(t, "topic", base, "contribution v1")
	input := map[string]any{"sourceWorkspaceId": f.ws, "sourceRepositoryId": fork.Id, "sourceBranch": "topic", "targetBranch": "main", "title": "External contribution"}
	rec := f.dev.call(t, "POST", f.pulls, input, 400, nil)
	if !strings.Contains(rec.Body.String(), "CONFIRM_PUBLIC_CONTRIBUTION") {
		t.Fatal(rec.Body.String())
	}
	input["confirmPublicContribution"] = true
	f.dev.call(t, "POST", f.path+"/grants", map[string]string{"userId": f.reviewerID, "role": "viewer"}, 201, nil)
	f.reviewer.call(t, "POST", f.pulls, input, 403, nil)
	for _, reviewers := range [][]string{{f.ownerID}, {id.NewUser().String()}, {}} {
		input["reviewerIds"] = reviewers
		f.dev.call(t, "POST", f.pulls, input, 403, nil)
	}
	delete(input, "reviewerIds")
	race := &browsePanel{cookies: f.dev.cookies, handler: f.panelWithHost(afterContributionSnapshot{f.client, func() {
		f.dev.call(t, "POST", f.path+"/protection-rules", map[string]any{"pattern": "unused", "denyDelete": true}, 201, nil)
	}})}
	pullConflict(t, race, f.pulls, input, "POLICY_CHANGED")
	var p generated.GitPullRequest
	f.dev.call(t, "POST", f.pulls, input, 201, &p)
	if p.BaseOid != base || p.HeadOid != head || p.SourceRepositoryId == nil || *p.SourceRepositoryId != fork.Id || p.SourceWorkspaceId == nil || *p.SourceWorkspaceId != f.ws {
		t.Fatal(p)
	}
	url := f.url(p)
	pub := fmt.Sprintf("%s/pull-requests/%d", public, p.Number)
	f.owner.call(t, "PATCH", url, map[string]any{"reviewerIds": []string{f.ownerID}}, 200, nil)
	f.dev.call(t, "PATCH", url, map[string]any{"reviewerIds": []string{}}, 403, nil)
	var edited generated.GitPullRequest
	f.dev.call(t, "PATCH", url, map[string]string{"title": "Updated"}, 200, &edited)
	if edited.ReviewerIds == nil || len(edited.ReviewerIds) != 0 {
		t.Fatal("reviewer assignments leaked")
	}
	f.dev.call(t, "POST", url+"/refresh", nil, 200, &edited)
	if len(edited.ReviewerIds) != 0 {
		t.Fatal("refresh leaked assignments")
	}
	f.owner.call(t, "GET", url, nil, 200, &edited)
	if len(edited.ReviewerIds) != 1 {
		t.Fatal("external edit removed reviewer")
	}
	var thread generated.GitPRThread
	f.owner.call(t, "POST", url+"/threads", map[string]any{"body": "please revise", "path": "README.md", "line": 1, "side": "right"}, 201, &thread)
	var discussions generated.GitPRThreadList
	reply := f.dev.call(t, "GET", url+"/threads", nil, 200, &discussions)
	if len(discussions.Items) != 1 || discussions.Items[0].Id != thread.Id || len(discussions.Items[0].Comments) != 1 ||
		discussions.Items[0].Comments[0].Body != "please revise" || strings.Contains(reply.Body.String(), f.ownerID) ||
		strings.Contains(reply.Body.String(), thread.RevisionId) || strings.Contains(reply.Body.String(), thread.Comments[0].Id) {
		t.Fatal("unsafe discussion projection", reply.Body.String())
	}
	f.reviewer.call(t, "GET", url+"/threads", nil, 403, nil)
	f.dev.call(t, "POST", url+"/threads/"+discussions.Items[0].Id+"/comments", map[string]string{"body": "updated proposal"}, 201, nil)
	publicRead := func(suffix, contains string) {
		t.Helper()
		rec := doJSON(t, f.owner.handler, "GET", pub+suffix, nil, nil)
		text := rec.Body.String()
		if rec.Code != 200 || !strings.Contains(text, contains) || strings.Contains(text, secret) || strings.Contains(text, fork.Id) || strings.Contains(text, "secret-draft") || strings.Contains(text, f.devID) {
			t.Fatalf("anonymous %s %d %s", suffix, rec.Code, text)
		}
	}
	publicRead("/threads", "updated proposal")
	publicRead("/diff?path=README.md", "contribution v1")
	f.owner.call(t, "GET", public+"/commits/"+head, nil, 404, nil)
	f.owner.call(t, "GET", public+"/commits/"+secret, nil, 404, nil)
	approve := func(p generated.GitPullRequest) {
		t.Helper()
		f.owner.call(t, "POST", f.url(p)+"/reviews", map[string]string{"state": "approved", "expectedHeadOid": p.HeadOid}, 201, nil)
	}
	approve(p)
	head2 := f.edit(t, "topic", head, "contribution v2")
	race.handler = f.panelWithHost(afterContributionSnapshot{f.client, func() {
		f.owner.call(t, "POST", target+"/protection-rules", map[string]any{"pattern": "unused", "denyDelete": true}, 201, nil)
	}})
	pullConflict(t, race, url+"/refresh", nil, "POLICY_CHANGED")
	f.owner.call(t, "GET", url, nil, 200, &edited)
	if edited.HeadOid != head {
		t.Fatal("stale refresh changed revision")
	}
	var refreshed generated.GitPullRequest
	f.owner.call(t, "POST", url+"/refresh", nil, 200, &refreshed)
	if refreshed.HeadOid != head2 || refreshed.CurrentRevisionId == p.CurrentRevisionId {
		t.Fatal(refreshed)
	}
	publicRead("/diff?revisionNumber=1&path=README.md", "contribution v1")
	publicRead("/diff?path=README.md", "contribution v2")
	pullConflict(t, f.owner, url+"/merge", mergeBody(p, "merge"), "REF_CHANGED")
	pullConflict(t, f.owner, url+"/merge", mergeBody(refreshed, "merge"), "PR_MERGE_BLOCKED")
	approve(refreshed)
	var merged generated.GitPullMergeResult
	f.owner.call(t, "POST", url+"/merge", mergeBody(refreshed, "merge"), 200, &merged)
	if merged.SourceBranchDeleted || merged.PullRequest.MergeCommitOid == nil {
		t.Fatal(merged)
	}
	f.dev.call(t, "GET", f.path+"/commits/topic", nil, 200, nil)
	remote := "https://" + f.webAddr + upstream.ClonePath
	f.git(nil, true, "clone", remote, "public-copy")
	if got := f.git(nil, true, "-C", "public-copy", "show", "main:README.md"); got != "contribution v2" {
		t.Fatal(got)
	}
	f.git(nil, false, "-C", "public-copy", "fetch", "origin", secret)
	f.git(nil, false, "-C", "public-copy", "cat-file", "-e", secret)
	f.owner.call(t, "GET", public+"/commits/"+secret, nil, 404, nil)
	sync := f.path + "/fork-sync"
	var preview, result generated.GitForkSyncResult
	f.dev.call(t, "POST", sync+"/preview", map[string]string{"branch": "main"}, 200, &preview)
	if preview.Status != "fast_forward" || preview.ForkOid != base || preview.UpstreamOid != *merged.PullRequest.MergeCommitOid {
		t.Fatal(preview)
	}
	pullConflict(t, f.dev, sync, map[string]string{"branch": "main", "expectedForkOid": head}, "REF_CHANGED")
	f.dev.call(t, "POST", sync, map[string]string{"branch": "main", "expectedForkOid": base}, 200, &result)
	if result.ResultOid == nil || *result.ResultOid != preview.UpstreamOid || f.readme(t).CommitOid != preview.UpstreamOid {
		t.Fatal(result)
	}

	// The same branch name is legal across repositories. Squash keeps independent histories.
	next := f.edit(t, "main", preview.UpstreamOid, "squashed contribution")
	input["sourceBranch"] = "main"
	var same generated.GitPullRequest
	f.dev.call(t, "POST", f.pulls, input, 201, &same)
	if same.HeadOid != next {
		t.Fatal(same)
	}
	approve(same)
	squash := mergeBody(same, "squash")
	delete(squash, "deleteSourceBranch")
	var squashed generated.GitPullMergeResult
	f.owner.call(t, "POST", f.url(same)+"/merge", squash, 200, &squashed)
	if squashed.SourceBranchDeleted || squashed.PullRequest.MergeCommitOid == nil || *squashed.PullRequest.MergeCommitOid == next {
		t.Fatal(squashed)
	}
	f.git(nil, true, "-C", "public-copy", "fetch", "origin")
	if got := f.git(nil, true, "-C", "public-copy", "show", "origin/main:README.md"); got != "squashed contribution" {
		t.Fatal(got)
	}
	f.dev.call(t, "POST", sync+"/preview", map[string]string{"branch": "main"}, 200, &preview)
	if preview.Status != "diverged" {
		t.Fatal(preview)
	}
	pullConflict(t, f.dev, sync, map[string]string{"branch": "main", "expectedForkOid": next}, "FORK_DIVERGED")
	if f.readme(t).CommitOid != next {
		t.Fatal("divergent fork overwritten")
	}
}

func TestGitPrivateForkRevocation(t *testing.T) {
	f := startPullFixture(t)
	defer f.stop()
	var grants generated.GitGrantList
	f.owner.call(t, "GET", f.path+"/grants", nil, 200, &grants)
	var grant string
	for _, g := range grants.Items {
		if g.UserId == f.devID {
			grant = g.Id
		}
	}
	if grant == "" {
		t.Fatal("missing developer grant")
	}
	base := "/api/v1/workspaces/" + f.ws + "/repositories"
	var fork, child generated.GitRepository
	if rec := f.dev.call(t, "POST", f.path+"/forks", map[string]string{"name": "restricted"}, 403, nil); !strings.Contains(rec.Body.String(), "FORK_NOT_ALLOWED") {
		t.Fatal(rec.Body.String())
	}
	f.dev.call(t, "PATCH", f.path, map[string]bool{"allowPrivateFork": true}, 403, nil)
	f.owner.call(t, "PATCH", f.path, map[string]bool{"allowPrivateFork": true}, 200, &fork)
	if !fork.AllowPrivateFork {
		t.Fatal("fork opt-in not saved")
	}
	f.dev.call(t, "POST", f.path+"/forks", map[string]string{"name": "restricted"}, 201, &fork)
	path := base + "/" + fork.Id
	if fork.Visibility != "private" || fork.ForkPrivateUpstream == nil || !*fork.ForkPrivateUpstream {
		t.Fatal(fork)
	}
	f.dev.call(t, "PATCH", path, map[string]bool{"allowPrivateFork": true}, 200, nil)
	f.dev.call(t, "POST", path+"/forks", map[string]string{"name": "nested"}, 201, &child)
	var backup generated.GitBackup
	f.dev.call(t, "POST", path+"/backups", nil, 201, &backup)
	item := path + "/backups/" + backup.Id
	f.dev.call(t, "POST", item+"/verify", nil, 200, nil)
	var restored generated.GitRepository
	f.dev.call(t, "POST", item+"/restore", map[string]string{"targetName": "restored-fork"}, 200, &restored)
	if restored.ForkPrivateUpstream == nil || !*restored.ForkPrivateUpstream || restored.ForkParentRepositoryId == nil || *restored.ForkParentRepositoryId != f.repo || restored.ForkParentWorkspaceId == nil || *restored.ForkParentWorkspaceId != f.ws {
		t.Fatal(restored)
	}
	f.dev.call(t, "PATCH", base+"/"+restored.Id, map[string]any{"visibility": "public", "confirmPublicHistory": true}, 403, nil)
	copyRepo := f
	copyRepo.path = path
	tip := copyRepo.readme(t).CommitOid
	f.dev.call(t, "POST", path+"/branches", map[string]string{"name": "private-change", "startRef": "main"}, 204, nil)
	proposalHead := copyRepo.edit(t, "private-change", tip, "review only")
	f.dev.call(t, "POST", path+"/grants", map[string]string{"userId": f.reviewerID, "role": "viewer"}, 201, nil)
	f.reviewer.call(t, "POST", f.pulls, map[string]string{"sourceRepositoryId": fork.Id, "sourceBranch": "private-change", "targetBranch": "main", "title": "viewer"}, 403, nil)
	var proposal generated.GitPullRequest
	f.dev.call(t, "POST", f.pulls, map[string]string{"sourceRepositoryId": fork.Id, "sourceBranch": "private-change", "targetBranch": "main", "title": "private proposal"}, 201, &proposal)
	public := map[string]any{"visibility": "public", "confirmPublicHistory": true}
	f.owner.call(t, "PATCH", f.path, public, 200, nil)
	// A later visibility change cannot opt the author into public review.
	pub := "/api/v1/public/repositories/" + f.ws + "/code/pull-requests"
	f.owner.call(t, "GET", pub+"/1/diff", nil, 404, nil)
	if rec := doJSON(t, f.owner.handler, "GET", pub, nil, nil); rec.Code != 200 || strings.Contains(rec.Body.String(), "private proposal") {
		t.Fatal(rec.Body.String())
	}
	rec := f.dev.call(t, "PATCH", path, public, 403, nil)
	if !strings.Contains(rec.Body.String(), "PRIVATE_UPSTREAM_FORK") {
		t.Fatal(rec.Body.String())
	}
	f.owner.call(t, "PATCH", f.path, map[string]string{"visibility": "private"}, 200, nil)
	f.dev.call(t, "POST", base, map[string]string{"name": "restricted"}, 409, nil)
	var issued generated.IssuedGitCredential
	f.dev.call(t, "POST", path+"/credentials", map[string]any{"kind": "token", "writable": true, "expiresInHours": 1}, 201, &issued)
	f.dev.call(t, "POST", path+"/credentials", map[string]any{"kind": "ssh", "writable": true, "publicKey": f.read(f.clientKey + ".pub"), "expiresInHours": 1}, 201, nil)
	remote := "https://" + f.webAddr + fork.ClonePath
	ssh := "ssh://git@" + f.sshAddr + fork.ClonePath
	f.git(issued.Token, true, "clone", remote, "before")
	f.git(nil, true, "ls-remote", ssh)
	f.git(nil, true, "-C", "before", "commit", "--allow-empty", "-m", "pending")
	copyRepo.edit(t, "private-change", proposalHead, "not submitted after revocation")
	f.owner.call(t, "DELETE", f.path+"/grants/"+grant, nil, 204, nil)
	var frozen generated.GitPullRequest
	f.owner.call(t, "POST", f.url(proposal)+"/refresh", nil, 200, &frozen)
	if !frozen.SourceMissing || frozen.HeadOid != proposalHead {
		t.Fatal(frozen)
	}
	var diff generated.GitComparison
	f.owner.call(t, "GET", f.url(proposal)+"/diff?path=README.md", nil, 200, &diff)
	if diff.HeadOid != proposalHead || !strings.Contains(diff.Patch, "review only") {
		t.Fatal(diff)
	}
	pullConflict(t, f.owner, f.url(proposal)+"/merge", mergeBody(proposal, "merge"), "REF_CHANGED")
	for _, url := range []string{path, path + "/refs", path + "/credentials", base + "/" + child.Id, base + "/" + restored.Id} {
		f.dev.call(t, "GET", url, nil, 404, nil)
	}
	f.dev.call(t, "POST", path+"/branches", map[string]string{"name": "blocked"}, 404, nil)
	var list generated.GitRepositoryList
	f.dev.call(t, "GET", base, nil, 200, &list)
	if len(list.Items) != 0 {
		t.Fatalf("revoked fork still visible: %+v", list)
	}
	f.git(issued.Token, false, "clone", remote, "after")
	f.git(nil, false, "ls-remote", ssh)
	f.git(issued.Token, false, "-C", "before", "push", "origin", "main")
	f.owner.call(t, "POST", f.path+"/grants", map[string]string{"userId": f.devID, "role": "viewer"}, 201, nil)
	f.dev.call(t, "GET", path, nil, 200, nil)
	f.owner.call(t, "DELETE", f.path, map[string]string{"confirmName": "code"}, 204, nil)
	f.dev.call(t, "GET", path, nil, 404, nil)
	f.git(issued.Token, false, "ls-remote", remote)
}

func TestGitCrossRepoRebaseAndAuthorizedCleanup(t *testing.T) {
	f := startPullFixture(t)
	defer f.stop()
	var fork generated.GitRepository
	f.owner.call(t, "PATCH", f.path, map[string]bool{"allowPrivateFork": true}, 200, nil)
	f.dev.call(t, "POST", f.path+"/forks", map[string]string{"name": "cleanup"}, 201, &fork)
	source := f
	source.path = "/api/v1/workspaces/" + f.ws + "/repositories/" + fork.Id
	source.dev.call(t, "POST", source.path+"/grants", map[string]string{"userId": f.ownerID, "role": "developer"}, 201, nil)
	// An identically named branch in the destination must survive source cleanup.
	for _, path := range []string{f.path, source.path} {
		f.dev.call(t, "POST", path+"/branches", map[string]string{"name": "topic", "startRef": "main"}, 204, nil)
	}
	base := source.readme(t).CommitOid
	head := source.edit(t, "topic", base, "rebased contribution")
	var p generated.GitPullRequest
	f.dev.call(t, "POST", f.pulls, map[string]string{"sourceRepositoryId": fork.Id, "sourceBranch": "topic", "targetBranch": "main", "title": "Rebase"}, 201, &p)
	var merged generated.GitPullMergeResult
	f.owner.call(t, "POST", f.url(p)+"/merge", mergeBody(p, "rebase"), 200, &merged)
	mapping := merged.PullRequest.RebasedCommits
	if !merged.SourceBranchDeleted || len(mapping) != 1 || mapping[0].OldOid != head || mapping[0].NewOid != f.readme(t).CommitOid {
		t.Fatalf("unexpected rebase receipt: %+v", merged)
	}
	f.dev.call(t, "GET", source.path+"/commits/topic", nil, 404, nil)
	f.dev.call(t, "GET", f.path+"/commits/topic", nil, 200, nil)
	var history generated.GitComparison
	f.owner.call(t, "GET", f.url(p)+"/diff?path=README.md", nil, 200, &history)
	if history.HeadOid != head || !strings.Contains(history.Patch, "rebased contribution") {
		t.Fatal(history)
	}
}

type revokeAtCandidate struct {
	*deliverypg.Store
	revoke func(context.Context) error
	called atomic.Bool
}

func (s *revokeAtCandidate) RecordPRMergeCandidate(ctx context.Context, target delivery.Repository, actor string, req delivery.MergeRequest, result delivery.MergeResult) error {
	s.called.Store(true)
	if err := s.revoke(ctx); err != nil {
		return err
	}
	return s.Store.RecordPRMergeCandidate(ctx, target, actor, req, result)
}

func TestGitCrossMergeRevokedAtCandidate(t *testing.T) {
	f := startPullFixture(t)
	f.owner.call(t, "PATCH", f.path, map[string]bool{"allowPrivateFork": true}, 200, nil)
	var fork generated.GitRepository
	f.owner.call(t, "POST", f.path+"/forks", map[string]string{"name": "race"}, 201, &fork)
	source := f
	source.path = "/api/v1/workspaces/" + f.ws + "/repositories/" + fork.Id
	var grant generated.GitGrant
	f.owner.call(t, "POST", source.path+"/grants", map[string]string{"userId": f.devID, "role": "developer"}, 201, &grant)
	base := source.readme(t).CommitOid
	f.dev.call(t, "POST", source.path+"/branches", map[string]string{"name": "topic", "startRef": "main"}, 204, nil)
	source.edit(t, "topic", base, "contribution")
	var p generated.GitPullRequest
	f.dev.call(t, "POST", f.pulls, map[string]string{"sourceRepositoryId": fork.Id, "sourceBranch": "topic", "targetBranch": "main", "title": "Contribution"}, 201, &p)
	f.stop()
	disk, err := gitexec.Open(t.Context(), filepath.Join(f.dir, "root"))
	if err != nil {
		t.Fatal(err)
	}
	store := &revokeAtCandidate{Store: deliverypg.New(f.pool, nil), revoke: func(ctx context.Context) error {
		// Change only the grant to prove the final check does not rely solely on policy_version.
		_, e := f.pool.Exec(ctx, `UPDATE delivery.repository_grants SET revoked_at=clock_timestamp() WHERE workspace_id=$1 AND repository_id=$2 AND id=$3`, f.ws, fork.Id, grant.Id)
		return e
	}}
	client := gitTestControl(t, f, gitserver.New(store, disk).ControlHandler())
	f.owner.handler = f.panelWithHost(client)
	f.dev.handler = f.owner.handler
	f.owner.call(t, "POST", f.url(p)+"/merge", mergeBody(p, "merge"), 403, nil)
	if !store.called.Load() || f.readme(t).CommitOid != base {
		t.Fatal("candidate was not stopped before ref publication")
	}
}

func TestGitCrossMergePinnedAfterBranchDeletion(t *testing.T) {
	f := startPullFixture(t)
	defer f.stop()
	f.owner.call(t, "PATCH", f.path, map[string]bool{"allowPrivateFork": true}, 200, nil)
	var fork generated.GitRepository
	f.dev.call(t, "POST", f.path+"/forks", map[string]string{"name": "retained"}, 201, &fork)
	source := f
	source.path = "/api/v1/workspaces/" + f.ws + "/repositories/" + fork.Id
	base := source.readme(t).CommitOid
	f.dev.call(t, "POST", source.path+"/branches", map[string]string{"name": "topic", "startRef": "main"}, 204, nil)
	head := source.edit(t, "topic", base, "retained")
	var p generated.GitPullRequest
	f.dev.call(t, "POST", f.pulls, map[string]string{"sourceRepositoryId": fork.Id, "sourceBranch": "topic", "targetBranch": "main", "title": "Retained"}, 201, &p)
	f.dev.call(t, "DELETE", source.path+"/branches", map[string]string{"name": "topic", "expectedOid": head}, 204, nil)
	f.owner.call(t, "POST", f.url(p)+"/merge", mergeBody(p, "merge"), 200, nil)
	if f.readme(t).CommitOid == base {
		t.Fatal("pinned contribution not merged")
	}
}
