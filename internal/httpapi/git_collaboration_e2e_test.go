//go:build linux || darwin

package httpapi_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/id"
)

func TestGitCollaboration(t *testing.T) {
	f := newGitFixture(t)
	stop := f.start()
	defer stop()
	ctx := t.Context()
	owner := &browsePanel{handler: f.panel()}
	const password = "example-team-password-2026!"
	var boot generated.BootstrapResponse
	rec := owner.call(t, "POST", "/api/v1/auth/bootstrap", map[string]string{"username": "founder", "password": password, "workspaceName": "Team"}, 201, &boot)
	owner.cookies = rec.Result().Cookies()
	ws := boot.DefaultWorkspace.Id
	base := "/api/v1/workspaces/" + ws + "/repositories"
	var repo generated.GitRepository
	owner.call(t, "POST", base, map[string]any{"name": "team", "initReadme": true}, 201, &repo)
	path := base + "/" + repo.Id
	var hidden generated.GitRepository
	owner.call(t, "POST", base, map[string]any{"name": "hidden"}, 201, &hidden)
	// Use a shared test password hash and obtain distinct sessions through the normal login endpoint.
	member := func(name string) (*browsePanel, string) {
		t.Helper()
		user := id.NewUser().String()
		if _, err := f.pool.Exec(ctx, `INSERT INTO access.users (id,username,password_hash,role)
			SELECT $1,$2,password_hash,'member' FROM access.users WHERE id=$3`, user, name, boot.User.Id); err != nil {
			t.Fatal(err)
		}
		if _, err := f.pool.Exec(ctx, "INSERT INTO access.workspace_members (workspace_id,user_id,role) VALUES ($1,$2,'member')", ws, user); err != nil {
			t.Fatal(err)
		}
		panel := &browsePanel{handler: owner.handler}
		panel.cookies = panel.call(t, "POST", "/api/v1/auth/login", map[string]string{"username": name, "password": password}, 200, nil).Result().Cookies()
		for _, suffix := range []string{"", "/refs", "/branches", "/grants", "/protection-rules", "/credentials", "/stats", "/delete-preview"} {
			panel.call(t, "GET", path+suffix, nil, 404, nil)
		}
		panel.call(t, "POST", path+"/branches", map[string]string{"name": "denied"}, 404, nil)
		return panel, user
	}
	viewer, viewerID := member("viewer")
	dev, devID := member("developer")
	grants := path + "/grants"
	for _, input := range []map[string]any{
		{"userId": id.NewUser().String(), "role": "viewer"},
		{"userId": devID, "role": "unknown"},
		{"userId": devID, "role": "viewer", "sourceKind": "owner"},
		{"userId": devID, "role": "viewer", "sourceKind": "project"},
		{"userId": devID, "extraActions": []string{"unsafe"}},
		{"userId": devID, "role": "admin", "expiresAt": time.Now().Add(-time.Hour)},
	} {
		owner.call(t, "POST", grants, input, 400, nil)
	}
	var direct generated.GitGrant
	owner.call(t, "POST", grants, map[string]string{"userId": viewerID, "role": "viewer"}, 201, nil)
	owner.call(t, "POST", grants, map[string]string{"userId": devID, "role": "developer", "sourceKind": "direct"}, 201, &direct)
	owner.call(t, "DELETE", base+"/"+hidden.Id+"/grants/"+direct.Id, nil, 404, nil)
	var list generated.GitGrantList
	owner.call(t, "GET", grants, nil, 200, &list)
	if len(list.Items) != 2 || !id.ValidGitGrant(direct.Id) {
		t.Fatalf("grants: %+v", list)
	}
	var repos generated.GitRepositoryList
	viewer.call(t, "GET", base+"?limit=1", nil, 200, &repos)
	if len(repos.Items) != 1 || repos.Items[0].Id != repo.Id {
		t.Fatalf("permissions must precede pagination: %+v", repos)
	}
	for _, suffix := range []string{"", "/refs", "/stats", "/branches", "/commits", "/protection-rules", "/blobs?path=README.md", "/archives?format=zip"} {
		viewer.call(t, "GET", path+suffix, nil, 200, nil)
	}
	for _, suffix := range []string{"/grants", "/delete-preview"} {
		viewer.call(t, "GET", path+suffix, nil, 403, nil)
	}
	viewer.call(t, "POST", path+"/branches", map[string]string{"name": "no"}, 403, nil)
	viewer.call(t, "POST", path+"/protection-rules", map[string]string{"pattern": "main"}, 403, nil)
	dev.call(t, "PATCH", path, map[string]string{"description": "denied"}, 403, nil)
	dev.call(t, "POST", path+"/archive", nil, 403, nil)
	credPath := path + "/credentials"
	issue := func(panel *browsePanel, write bool, status int) generated.IssuedGitCredential {
		t.Helper()
		var out generated.IssuedGitCredential
		rec := panel.call(t, "POST", credPath, map[string]any{"kind": "token", "writable": write, "expiresInHours": 1}, status, nil)
		if status == 201 {
			decodeJSON(t, rec.Body.Bytes(), &out)
			if out.Token == nil {
				t.Fatal("missing one-time token")
			}
		}
		return out
	}
	issue(viewer, true, 403)
	read := issue(viewer, false, 201)
	write := issue(dev, true, 201)
	dev.call(t, "POST", credPath, map[string]any{"kind": "ssh", "writable": true, "publicKey": f.read(f.clientKey + ".pub"), "expiresInHours": 1}, 201, nil)
	var creds generated.GitCredentialList
	viewer.call(t, "GET", credPath, nil, 200, &creds)
	if len(creds.Items) != 1 || creds.Items[0].Id != read.Credential.Id {
		t.Fatalf("credential isolation: %+v", creds)
	}
	owner.call(t, "GET", credPath, nil, 200, &creds)
	if len(creds.Items) != 3 {
		t.Fatalf("admin credentials: %+v", creds)
	}
	viewer.call(t, "DELETE", credPath+"/"+write.Credential.Id, nil, 403, nil)
	remote := "https://" + f.webAddr + repo.ClonePath
	sshRemote := "ssh://git@" + f.sshAddr + repo.ClonePath
	git := f.git
	git(read.Token, true, "clone", remote, "b")
	git(nil, true, "-C", "b", "commit", "--allow-empty", "-m", "native")
	git(read.Token, false, "-C", "b", "push", "origin", "main")
	git(write.Token, true, "-C", "b", "push", "origin", "main")
	tip := git(nil, true, "-C", "b", "rev-parse", "HEAD")
	git(nil, true, "ls-remote", sshRemote)
	git(nil, true, "-C", "b", "commit", "--allow-empty", "-m", "blocked")

	rules := path + "/protection-rules"
	var mainRule generated.GitProtectionRule
	protect := map[string]any{"pattern": "main", "requirePullRequest": true, "denyDelete": true, "requiredChecks": []string{"build"}}
	owner.call(t, "POST", rules, protect, 201, &mainRule)
	if !id.ValidGitProtectionRule(mainRule.Id) || !mainRule.DenyForcePush || !mainRule.DisallowSelfApproval || !mainRule.DismissStaleApprovals {
		t.Fatalf("protection defaults: %+v", mainRule)
	}
	owner.call(t, "POST", rules, protect, 409, nil)
	owner.call(t, "DELETE", base+"/"+hidden.Id+"/protection-rules/"+mainRule.Id, nil, 404, nil)
	owner.call(t, "PATCH", base+"/"+hidden.Id+"/protection-rules/"+mainRule.Id, map[string]bool{"requirePullRequest": false}, 404, nil)
	owner.call(t, "POST", rules, map[string]string{"pattern": "bad pattern"}, 400, nil)
	owner.call(t, "PATCH", rules+"/"+mainRule.Id, map[string]int{"requiredApprovals": 21}, 400, nil)
	if out := git(write.Token, false, "-C", "b", "push", "origin", "main"); !strings.Contains(out, "pre-receive hook declined") {
		t.Fatalf("unexpected rejection: %s", out)
	}
	commit := func(branch, oid, content string) map[string]any {
		return map[string]any{"branch": branch, "expectedHeadOid": oid, "message": "edit", "operations": []map[string]string{
			{"kind": "update", "path": "README.md", "content": content},
		}}
	}
	expectConflict := func(method, suffix, code string, body any) {
		t.Helper()
		var problem generated.ErrorResponse
		dev.call(t, method, path+suffix, body, 409, &problem)
		if problem.Code != code {
			t.Fatalf("got %s want %s", problem.Code, code)
		}
	}
	expectConflict("POST", "/commits", "PULL_REQUEST_REQUIRED", commit("main", tip, "no"))
	expectConflict("DELETE", "/branches", "PROTECTED_DEFAULT_BRANCH", map[string]string{"name": "main", "expectedOid": tip})
	for _, name := range []string{"feature/edit", "feature/pick", "feature/conflict"} {
		dev.call(t, "POST", path+"/branches", map[string]string{"name": name, "startRef": "main"}, 204, nil)
	}
	expectConflict("POST", "/branches", "REF_EXISTS", map[string]string{"name": "feature/edit"})
	var edited, other generated.GitWebCommitResult
	change := commit("feature/edit", tip, "更新说明")
	dev.call(t, "POST", path+"/commits", change, 201, &edited)
	expectConflict("POST", "/commits", "REF_CHANGED", change)
	expectConflict("POST", "/commits", "EMPTY_COMMIT", commit("feature/edit", edited.CommitOid, "更新说明"))
	dev.call(t, "POST", path+"/commits", commit("feature/conflict", tip, "different"), 201, &other)
	var detail generated.GitCommitDetail
	viewer.call(t, "GET", path+"/commits/"+edited.CommitOid, nil, 200, &detail)
	if detail.Commit.Committer.Name != "developer" || detail.Commit.Author.Name != "developer" || !strings.Contains(detail.Commit.Committer.Email, devID) {
		t.Fatalf("web commit actor: %+v", detail.Commit)
	}
	pick := func(target, head string) map[string]string {
		return map[string]string{"targetBranch": target, "expectedHeadOid": head, "commitRef": edited.CommitOid}
	}
	expectConflict("POST", "/cherry-pick", "PULL_REQUEST_REQUIRED", pick("main", tip))
	var picked generated.GitCherryPickResult
	dev.call(t, "POST", path+"/cherry-pick", pick("feature/pick", tip), 201, &picked)
	if picked.TreeOid != edited.TreeOid || picked.SourceCommitOid != edited.CommitOid {
		t.Fatalf("cherry-pick: %+v", picked)
	}
	var conflict struct {
		Code    string
		Details struct{ ConflictFiles []string }
	}
	dev.call(t, "POST", path+"/cherry-pick", pick("feature/conflict", other.CommitOid), 409, &conflict)
	if conflict.Code != "MERGE_CONFLICT" || !cmp.Equal(conflict.Details.ConflictFiles, []string{"README.md"}) {
		t.Fatalf("missing conflicts: %+v", conflict)
	}
	file := map[string]string{"kind": "create", "path": "binary.dat", "content": "AP8=", "encoding": "base64"}
	batch := map[string]any{"branch": "feature/new", "createBranch": true, "baseRef": "main", "expectedHeadOid": tip, "message": "binary", "operations": []map[string]string{file}}
	var added generated.GitWebCommitResult
	dev.call(t, "POST", path+"/commits", batch, 201, &added)
	git(write.Token, true, "-C", "b", "fetch", "origin", "feature/new")
	if data := git(nil, true, "-C", "b", "show", "FETCH_HEAD:binary.dat"); data != "\x00\xff" {
		t.Fatalf("binary mismatch %q", data)
	}
	batch["branch"], batch["createBranch"], batch["expectedHeadOid"] = "feature/new", false, added.CommitOid
	delete(batch, "baseRef")
	expectConflict("POST", "/commits", "PATH_EXISTS", batch)
	file["content"] = "invalid"
	dev.call(t, "POST", path+"/commits", batch, 400, nil)
	batch["operations"] = []map[string]string{{"kind": "delete", "path": "binary.dat"}}
	dev.call(t, "POST", path+"/commits", batch, 201, nil)
	tags := path + "/tags"
	dev.call(t, "POST", tags, map[string]any{"name": "release/v1.0", "targetRef": "feature/edit", "annotated": true, "message": "v1"}, 204, nil)
	var tagList generated.GitTagList
	viewer.call(t, "GET", tags, nil, 200, &tagList)
	if len(tagList.Items) != 1 || !tagList.Items[0].Annotated || tagList.Items[0].TargetOid != edited.CommitOid {
		t.Fatalf("tag: %+v", tagList)
	}
	tag := tagList.Items[0]
	expectConflict("DELETE", "/tags", "REF_CHANGED", map[string]string{"name": tag.Name, "expectedOid": tag.TargetOid})
	dev.call(t, "DELETE", tags, map[string]string{"name": tag.Name, "expectedOid": tag.Oid}, 204, nil)
	var featureRule generated.GitProtectionRule
	owner.call(t, "POST", rules, map[string]string{"pattern": "feature/*"}, 201, &featureRule)
	del := map[string]string{"name": "feature/pick", "expectedOid": picked.NewCommitOid}
	expectConflict("DELETE", "/branches", "DELETE_DENIED", del)
	git(write.Token, false, "-C", "b", "push", "origin", ":feature/pick")
	owner.call(t, "DELETE", rules+"/"+featureRule.Id, nil, 204, nil)
	dev.call(t, "DELETE", path+"/branches", del, 204, nil)
	owner.call(t, "PATCH", rules+"/"+mainRule.Id, map[string]any{"bypassUserIds": []string{devID}, "requiredApprovals": 2}, 200, &mainRule)
	if !mainRule.RequirePullRequest || !mainRule.DenyDelete || mainRule.RequiredApprovals != 2 || !cmp.Equal(mainRule.RequiredChecks, []string{"build"}) {
		t.Fatalf("lost sparse fields: %+v", mainRule)
	}
	git(write.Token, true, "-C", "b", "push", "origin", "main")
	tip = git(nil, true, "-C", "b", "rev-parse", "HEAD")
	dev.call(t, "POST", path+"/commits", commit("main", tip, "bypass"), 201, nil)
	owner.call(t, "PATCH", rules+"/"+mainRule.Id, map[string]any{"bypassUserIds": []string{}}, 200, nil)
	expectConflict("POST", "/commits", "PULL_REQUEST_REQUIRED", commit("main", tip, "denied"))

	var project generated.GitGrant
	owner.call(t, "POST", grants, map[string]any{"userId": devID, "role": "viewer", "sourceKind": "project", "sourceId": id.NewProject().String(), "extraActions": []string{"write"}}, 201, &project)
	owner.call(t, "DELETE", grants+"/"+direct.Id, nil, 204, nil)
	dev.call(t, "GET", path, nil, 200, nil)
	git(write.Token, true, "-C", "b", "push", "origin", "HEAD:refs/heads/still-authorized")
	f.pausePush(sshRemote, func() {
		owner.call(t, "DELETE", grants+"/"+project.Id, nil, 204, nil)
	}, false)
	git(write.Token, false, "clone", remote, "revoked")
	git(write.Token, false, "-C", "b", "push", "origin", "HEAD:refs/heads/revoked")
	git(nil, false, "ls-remote", sshRemote)
	dev.call(t, "GET", path, nil, 404, nil)
	dev.call(t, "POST", path+"/branches", map[string]string{"name": "revoked"}, 404, nil)
	dev.call(t, "GET", base, nil, 200, &repos)
	if len(repos.Items) != 0 {
		t.Fatal("revoked repository still listed")
	}
	// A test-only trigger revokes the grant exactly when pre-receive records
	// the accepted intent, before reference-transaction can prepare its ref.
	owner.call(t, "POST", grants, map[string]string{"userId": devID, "role": "developer"}, 201, nil)
	if _, err := f.pool.Exec(ctx, `CREATE FUNCTION delivery.test_revoke_after_intent() RETURNS trigger LANGUAGE plpgsql AS $$
	BEGIN
		UPDATE delivery.repository_grants SET revoked_at = now()
		WHERE workspace_id = NEW.workspace_id AND repository_id = NEW.repository_id
		AND user_id = NEW.actor_id AND revoked_at IS NULL;
		RETURN NEW;
	END $$;
	CREATE TRIGGER revoke_after_intent AFTER INSERT ON delivery.git_pushes
	FOR EACH ROW EXECUTE FUNCTION delivery.test_revoke_after_intent()`); err != nil {
		t.Fatal(err)
	}
	git(write.Token, false, "-C", "b", "push", "origin", "HEAD:refs/heads/prepared")
	dev.call(t, "GET", path, nil, 404, nil)
	assertGitActor(t, f, ws, repo.Id, devID, "git.push.not_applied")
	var refs generated.GitRefList
	owner.call(t, "GET", path+"/refs", nil, 200, &refs)
	for _, ref := range refs.Items {
		if ref.Name == "refs/heads/prepared" || ref.Name == "refs/heads/review" {
			t.Fatalf("revoked push updated %s", ref.Name)
		}
	}
	if _, err := f.pool.Exec(ctx, `DROP TRIGGER revoke_after_intent ON delivery.git_pushes; DROP FUNCTION delivery.test_revoke_after_intent()`); err != nil {
		t.Fatal(err)
	}
	// Use a database clock transition so expiry is deterministic even on a slow runner.
	var temporary generated.GitGrant
	owner.call(t, "POST", grants, map[string]any{"userId": devID, "role": "viewer", "expiresAt": time.Now().Add(time.Hour)}, 201, &temporary)
	git(write.Token, true, "ls-remote", remote)
	git(write.Token, false, "-C", "b", "push", "origin", "HEAD:refs/heads/downgraded")
	if _, err := f.pool.Exec(ctx, "UPDATE delivery.repository_grants SET expires_at=now() WHERE workspace_id=$1 AND repository_id=$2 AND id=$3", ws, repo.Id, temporary.Id); err != nil {
		t.Fatal(err)
	}
	git(write.Token, false, "ls-remote", remote)
	dev.call(t, "GET", path, nil, 404, nil)
	for range 2 {
		viewer.call(t, "DELETE", credPath+"/"+read.Credential.Id, nil, 204, nil)
	}
	git(read.Token, false, "ls-remote", remote)
	verifyGitDelegatedAdmin(t, f, owner, viewer, ws, repo, viewerID, write.Credential.Id)
	for _, action := range []string{"git.push", "git.web_commit", "git.cherry_pick", "git.branch.create", "git.branch.delete", "git.tag.create", "git.tag.delete", "git.credential.issue"} {
		assertGitActor(t, f, ws, repo.Id, devID, action)
	}
	for _, action := range []string{"git.grant.create", "git.grant.revoke", "git.protection_rule.create", "git.protection_rule.update", "git.protection_rule.delete"} {
		assertGitActor(t, f, ws, repo.Id, boot.User.Id, action)
	}
}

func assertGitActor(t *testing.T, f gitFixture, ws, repo, actor, action string) {
	t.Helper()
	var ok bool
	err := f.pool.QueryRow(t.Context(), `SELECT EXISTS(SELECT 1 FROM access.audit_logs
		WHERE workspace_id=$1 AND target_id=$2 AND actor_id=$3 AND action=$4 AND result='success')`, ws, repo, actor, action).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("missing audit for %s by %s: %v", action, actor, err)
	}
}

func verifyGitDelegatedAdmin(t *testing.T, f gitFixture, owner, viewer *browsePanel, ws string, repo generated.GitRepository, user, cred string) {
	t.Helper()
	base := "/api/v1/workspaces/" + ws + "/repositories"
	path := base + "/" + repo.Id
	grant := func(action string) {
		t.Helper()
		owner.call(t, "POST", path+"/grants", map[string]any{"userId": user, "extraActions": []string{action}}, 201, nil)
	}
	grant("publish")
	viewer.call(t, "PATCH", path, map[string]any{"visibility": "public", "confirmPublicHistory": true, "name": "mixed"}, 403, nil)
	viewer.call(t, "PATCH", path, map[string]any{"visibility": "public", "confirmPublicHistory": true}, 200, nil)
	viewer.call(t, "PATCH", path, map[string]string{"visibility": "private"}, 200, nil)
	viewer.call(t, "GET", path+"/grants", nil, 403, nil)
	grant("admin")
	viewer.call(t, "GET", path+"/grants", nil, 200, nil)
	viewer.call(t, "DELETE", path+"/credentials/"+cred, nil, 204, nil)
	viewer.call(t, "PATCH", path, map[string]string{"defaultBranch": "feature/edit"}, 200, nil)
	viewer.call(t, "PATCH", path, map[string]string{"description": "delegated"}, 200, nil)
	viewer.call(t, "POST", path+"/archive", nil, 200, nil)
	viewer.call(t, "POST", path+"/unarchive", nil, 200, nil)
	viewer.call(t, "GET", path+"/delete-preview", nil, 200, nil)
	viewer.call(t, "DELETE", path, map[string]string{"confirmName": repo.Name}, 204, nil)
	var repos generated.GitRepositoryList
	viewer.call(t, "GET", base+"?includeDeleted=true", nil, 200, &repos)
	if len(repos.Items) != 1 || repos.Items[0].DeletedAt == nil {
		t.Fatalf("missing admin recovery entry: %+v", repos)
	}
	viewer.call(t, "POST", path+"/restore", nil, 200, nil)
	for _, action := range []string{"git.visibility", "git.credential.revoke", "git.default_branch", "git.edit", "git.archive", "git.unarchive", "git.delete", "git.restore"} {
		assertGitActor(t, f, ws, repo.Id, user, action)
	}
}
