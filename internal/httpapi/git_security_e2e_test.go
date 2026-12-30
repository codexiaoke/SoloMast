//go:build linux || darwin

package httpapi_test

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitlocal"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/id"
)

// Drop the response after the real host has committed, or before it receives the request.
type lostMergeReceipt struct {
	*gitlocal.Client
	beforeSend bool
}

func (h lostMergeReceipt) MergePullRequest(ctx context.Context, r delivery.Repository, actor id.UserID, req delivery.MergeRequest) (delivery.MergeResult, error) {
	if !h.beforeSend {
		if _, err := h.Client.MergePullRequest(ctx, r, actor, req); err != nil {
			return delivery.MergeResult{}, err
		}
	}
	return delivery.MergeResult{}, io.ErrUnexpectedEOF
}

func (h lostMergeReceipt) MergeCrossRepoPR(ctx context.Context, r delivery.Repository, p delivery.PullRequest, actor string, req delivery.MergeRequest) (delivery.MergeResult, error) {
	if _, err := h.Client.MergeCrossRepoPR(ctx, r, p, actor, req); err != nil {
		return delivery.MergeResult{}, err
	}
	return delivery.MergeResult{}, io.EOF
}

func TestGitMergeReceiptRecovery(t *testing.T) {
	f := startPullFixture(t)
	defer f.stop()
	pending := func(p generated.GitPullRequest, want bool) {
		t.Helper()
		var held bool
		err := f.pool.QueryRow(t.Context(), `SELECT merge_operation_id <> '' FROM delivery.pull_requests
            WHERE workspace_id=$1 AND repository_id=$2 AND id=$3`, f.ws, f.repo, p.Id).Scan(&held)
		if err != nil || held != want {
			t.Fatalf("reservation = %v, want %v: %v", held, want, err)
		}
	}
	lose := func(p generated.GitPullRequest, strategy string, before bool) {
		t.Helper()
		panel := &browsePanel{handler: f.panelWithHost(lostMergeReceipt{Client: f.client, beforeSend: before}), cookies: f.owner.cookies}
		var problem generated.ErrorResponse
		panel.call(t, "POST", f.url(p)+"/merge", mergeBody(p, strategy), 503, &problem)
		if problem.Code != "GIT_MERGE_RECEIPT_PENDING" {
			t.Fatal(problem)
		}
		pending(p, true)
	}

	p := f.create(t, "landed", false, "confirmed by Git")
	lose(p, "merge", false)
	tip := f.readme(t).CommitOid
	if tip == p.BaseOid {
		t.Fatal("host did not merge")
	}
	f.gates(t, p, "merge", "MERGE_RECONCILIATION_REQUIRED")
	var recovered generated.GitPullRequest
	f.reviewer.call(t, "POST", f.url(p)+"/refresh", nil, 200, &recovered)
	if recovered.State != "merged" || recovered.MergeCommitOid == nil || *recovered.MergeCommitOid != tip || recovered.MergedBy == nil || *recovered.MergedBy != f.ownerID || recovered.CurrentRevisionId != p.CurrentRevisionId {
		t.Fatal(recovered)
	}
	pending(p, false)
	assertGitActor(t, f.gitFixture, f.ws, f.repo, f.ownerID, "git.pr.merge")

	p = f.create(t, "not-sent", false, "safe retry")
	lose(p, "squash", true)
	if f.readme(t).CommitOid != p.BaseOid {
		t.Fatal("unexpected write")
	}
	var retry generated.GitPullMergeResult
	f.owner.call(t, "POST", f.url(p)+"/merge", mergeBody(p, "squash"), 200, &retry)
	if retry.PullRequest.State != "merged" {
		t.Fatal(retry)
	}
	pending(p, false)

	var fork generated.GitRepository
	f.owner.call(t, "PATCH", f.path, map[string]bool{"allowPrivateFork": true}, 200, nil)
	f.dev.call(t, "POST", f.path+"/forks", map[string]string{"name": "contribution"}, 201, &fork)
	source := f
	source.path = "/api/v1/workspaces/" + f.ws + "/repositories/" + fork.Id
	head := source.edit(t, "main", source.readme(t).CommitOid, "cross-repo contribution")
	f.dev.call(t, "POST", f.pulls, map[string]string{"sourceRepositoryId": fork.Id, "sourceBranch": "main", "targetBranch": "main", "title": "Cross-repo"}, 201, &p)
	lose(p, "rebase", false)
	tip = f.readme(t).CommitOid
	f.owner.call(t, "POST", f.url(p)+"/merge", mergeBody(p, "rebase"), 200, &retry)
	mapping := retry.PullRequest.RebasedCommits
	if retry.PullRequest.State != "merged" || len(mapping) != 1 || mapping[0].OldOid != head || mapping[0].NewOid != tip || f.readme(t).CommitOid != tip || retry.SourceBranchDeleted {
		t.Fatal(retry)
	}
	pending(p, false)

	p = f.create(t, "uncertain", false, "ambiguous")
	lose(p, "squash", false)
	f.edit(t, "main", f.readme(t).CommitOid, "unrelated change")
	pullConflict(t, f.owner, f.url(p)+"/refresh", nil, "MERGE_RECONCILIATION_REQUIRED")
	pullConflict(t, f.owner, f.url(p)+"/merge", mergeBody(p, "squash"), "MERGE_RECONCILIATION_REQUIRED")
	pending(p, true)
}

func TestGitSecurityBoundaries(t *testing.T) {
	f := startPullFixture(t)
	defer f.stop()

	creds := f.path + "/credentials"
	key := map[string]any{"kind": "ssh", "publicKey": f.read(f.clientKey + ".pub"), "expiresInHours": 1}
	var issued generated.IssuedGitCredential
	f.dev.call(t, "POST", creds, key, 201, &issued)
	pullConflict(t, f.reviewer, creds, key, "SSH_KEY_ALREADY_REGISTERED")
	if _, err := f.pool.Exec(t.Context(), "UPDATE delivery.repository_credentials SET expires_at=now() WHERE workspace_id=$1 AND repository_id=$2 AND id=$3", f.ws, f.repo, issued.Credential.Id); err != nil {
		t.Fatal(err)
	}
	pullConflict(t, f.reviewer, creds, key, "SSH_KEY_ALREADY_REGISTERED")
	f.dev.call(t, "DELETE", creds+"/"+issued.Credential.Id, nil, 204, nil)
	f.reviewer.call(t, "POST", creds, key, 201, nil)

	grants := f.path + "/grants"
	expires := time.Now().UTC().Truncate(time.Second).Add(time.Hour)
	f.owner.call(t, "POST", grants, map[string]any{"userId": f.reviewerID, "role": "viewer", "extraActions": []string{"admin"}, "expiresAt": expires}, 201, nil)
	for _, body := range []map[string]any{
		{"userId": f.reviewerID, "role": "admin", "expiresAt": expires},
		{"userId": f.devID, "role": "admin", "expiresAt": expires},
		{"userId": f.devID, "role": "viewer", "extraActions": []string{"publish"}, "expiresAt": expires},
		{"userId": f.devID, "role": "viewer", "extraActions": []string{"write"}, "expiresAt": expires},
		{"userId": f.devID, "role": "viewer"},
		{"userId": f.devID, "role": "viewer", "expiresAt": expires.Add(time.Second)},
	} {
		var problem generated.ErrorResponse
		f.reviewer.call(t, "POST", grants, body, 403, &problem)
		if problem.Code != "FORBIDDEN" {
			t.Fatal(problem)
		}
	}
	f.reviewer.call(t, "POST", grants, map[string]any{"userId": f.devID, "role": "viewer", "expiresAt": expires}, 201, nil)

	rules := f.path + "/protection-rules"
	var rule generated.GitProtectionRule
	check := strings.Repeat("测", 255)
	f.owner.call(t, "POST", rules, map[string]any{"pattern": "check", "requiredChecks": []string{check + "试"}}, 400, nil)
	f.owner.call(t, "POST", rules, map[string]any{"pattern": "check", "requiredChecks": []string{check}}, 201, &rule)
	f.owner.call(t, "PATCH", rules+"/"+rule.Id, map[string]any{"requiredChecks": []string{check + "试"}}, 400, nil)

	outer := f.create(t, "topic", false, "one")
	f.dev.call(t, "POST", f.path+"/branches", map[string]string{"name": "nested", "startRef": "topic"}, 204, nil)
	f.edit(t, "nested", outer.HeadOid, "two")
	var nested generated.GitPullRequest
	f.dev.call(t, "POST", f.pulls, map[string]string{"title": "Nested", "sourceBranch": "nested", "targetBranch": "topic"}, 201, &nested)
	f.owner.call(t, "POST", f.url(nested)+"/merge", mergeBody(nested, "merge"), 200, nil)
	f.dev.call(t, "POST", f.url(outer)+"/refresh", nil, 200, &outer)
	f.gates(t, outer, "merge")
	f.gates(t, outer, "rebase", "REBASE_MERGE_COMMIT")
	pullConflict(t, f.owner, f.url(outer)+"/merge", mergeBody(outer, "rebase"), "PR_MERGE_BLOCKED")

	// The live source differs from the last stored revision before archival.
	f.edit(t, "topic", outer.HeadOid, "three")
	f.owner.call(t, "POST", f.path+"/archive", nil, 200, nil)
	refreshCount := func() int {
		t.Helper()
		var n int
		if err := f.pool.QueryRow(t.Context(), "SELECT count(*) FROM access.audit_logs WHERE workspace_id=$1 AND target_id=$2 AND action='git.pr.refresh'", f.ws, f.repo).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := refreshCount()
	var diff generated.GitComparison
	f.dev.call(t, "GET", f.url(outer)+"/diff", nil, 200, &diff)
	f.gates(t, outer, "merge")
	var detail generated.GitPullRequestDetail
	f.dev.call(t, "GET", f.url(outer), nil, 200, &detail)
	if diff.HeadOid != outer.HeadOid || detail.CurrentRevisionId != outer.CurrentRevisionId || refreshCount() != before {
		t.Fatalf("archived read refreshed PR: %+v", detail)
	}
	pullConflict(t, f.owner, f.url(outer)+"/refresh", nil, "REPOSITORY_ARCHIVED")
}
