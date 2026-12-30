package gitexec

import (
	"context"
	"errors"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
)

func TestPlanMirrorSync(t *testing.T) {
	t.Parallel()
	scope := delivery.MirrorScope{AllowedBranches: []string{"main", "team/", "fix/*"}, AllowedTags: []string{"refs/tags/v**"}}
	baseline := map[string]string{heads + "main": "a", heads + "team/deleted": "b", heads + "team/rewritten": "c",
		heads + "team/changed": "d", tags + "v1": "e", heads + "ignored": "f"}
	source := []delivery.Ref{
		{Name: heads + "main", OID: "g"}, {Name: heads + "fix/new", OID: "h"}, {Name: heads + "fix/a/b", OID: "i"},
		{Name: heads + "team/rewritten", OID: "j"}, {Name: heads + "team/changed", OID: "k"},
		{Name: tags + "v1", OID: "l"}, {Name: tags + "other", OID: "m"}, {Name: "refs/pull/1/head", OID: "n"},
		{Name: heads + "team/sub/same", OID: "o"},
	}
	target := []delivery.Ref{
		{Name: heads + "main", OID: "a"}, {Name: heads + "team/deleted", OID: "b"},
		{Name: heads + "team/rewritten", OID: "c"}, {Name: heads + "team/changed", OID: "z"},
		{Name: tags + "v1", OID: "e"}, {Name: heads + "team/sub/same", OID: "o"},
	}
	var checked []string
	plan, err := delivery.PlanMirrorSync(delivery.MirrorPull, scope, baseline, source, target, func(old, next string) (bool, error) {
		checked = append(checked, old+next)
		return old == "a", nil
	})
	if err != nil || !plan.HasBlockers || plan.Direction != delivery.MirrorPull || !cmp.Equal(checked, []string{"ag", "cj"}) {
		t.Fatalf("ancestry %v, plan %+v: %v", checked, plan, err)
	}
	checkMirrorActions(t, plan.SafeChanges, map[string]delivery.MirrorRefAction{
		heads + "fix/new": delivery.MirrorCreate, heads + "main": delivery.MirrorFastForward, heads + "team/sub/same": delivery.MirrorNoop,
	})
	checkMirrorActions(t, plan.BlockedChanges, map[string]delivery.MirrorRefAction{
		heads + "team/deleted": delivery.MirrorDelete, heads + "team/rewritten": delivery.MirrorNonFastForward,
		heads + "team/changed": delivery.MirrorDiverged, tags + "v1": delivery.MirrorTagChanged,
	})
	for _, ref := range plan.BlockedChanges {
		if ref.BlockedReason == "" || ref.ApprovedForce || ref.LastBaselineOID != baseline[ref.Name] {
			t.Errorf("incomplete blocked change %+v", ref)
		}
	}
	checkErr := errors.New("object read error")
	_, err = delivery.PlanMirrorSync(delivery.MirrorPush, scope, baseline, source, target, func(string, string) (bool, error) {
		return false, checkErr
	})
	if !errors.Is(err, checkErr) {
		t.Errorf("lost ancestry error: %v", err)
	}
	plan, err = delivery.PlanMirrorSync(delivery.MirrorPush, scope, nil, source[:1], target[:1], nil)
	if err != nil || !plan.HasBlockers || plan.BlockedChanges[0].Action != delivery.MirrorDiverged {
		t.Fatalf("unknown baseline allowed a write: %+v %v", plan, err)
	}
}

func checkMirrorActions(t *testing.T, refs []delivery.MirrorRefPlan, want map[string]delivery.MirrorRefAction) {
	t.Helper()
	got := make(map[string]delivery.MirrorRefAction)
	for _, ref := range refs {
		got[ref.Name] = ref.Action
	}
	if diff := cmp.Diff(want, got); diff != "" || len(refs) != len(want) {
		t.Fatalf("unexpected actions %+v (-want +got): %s", refs, diff)
	}
}

func newMirrorFixture(t *testing.T) (remote, local *remoteFixture) {
	t.Helper()
	remote = newRemoteFixture(t, "sha1", delivery.RemoteAuth{})
	remote.git(t, "", "config", "http.receivepack", "true")
	remote.repo.State = "provisioning"
	if err := remote.Prepare(t.Context(), remote.repo); err != nil {
		t.Fatal(err)
	}
	remote.repo.State = "ready"
	dir, err := remote.path(remote.repo)
	if err != nil {
		t.Fatal(err)
	}
	return remote, &remoteFixture{Storage: remote.Storage, source: dir}
}

func mirrorSync(t *testing.T, f *remoteFixture, direction delivery.MirrorDirection, scope delivery.MirrorScope,
	baseline map[string]string, approvals []delivery.MirrorForceAction) (delivery.MirrorSyncResult, string) {
	t.Helper()
	op := id.NewOperation().String()
	sync := f.SyncPullMirror
	if direction == delivery.MirrorPush {
		sync = f.SyncPushMirror
	}
	result, err := sync(t.Context(), f.repo, op, f.locator, scope, baseline, f.auth, f.policy, MirrorGuard{Approvals: approvals})
	if err != nil {
		t.Fatalf("sync %s: %+v, %v", direction, result, err)
	}
	if _, err := os.Lstat(filepath.Join(f.root, "staging", op)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("staging cleanup: %v", err)
	}
	return result, filepath.Join(f.root, "mirror-recovery", f.repo.ID, op+".git")
}

func TestPullMirror(t *testing.T) {
	t.Parallel()
	f, local := newMirrorFixture(t)
	const main, topic, tag = heads + "main", heads + "topic/old", tags + "v1"
	scope := delivery.MirrorScope{AllowedBranches: []string{"main", "topic/**"}, AllowedTags: []string{"v*"}}
	first := f.commit(t, "", map[string]string{"README": "one"})
	for _, name := range []string{main, topic, heads + "unselected", "refs/pull/1/head"} {
		f.git(t, "", "update-ref", name, first)
	}
	f.git(t, "", "tag", "-a", "v1", "-m", "original")
	tagOID := f.git(t, "", "rev-parse", tag)
	initial, _ := mirrorSync(t, f, delivery.MirrorPull, scope, nil, nil)
	checkMirrorActions(t, initial.Applied, map[string]delivery.MirrorRefAction{
		main: delivery.MirrorCreate, topic: delivery.MirrorCreate, tag: delivery.MirrorCreate,
	})
	want := map[string]string{main: first, topic: first, tag: tagOID}
	if diff := cmp.Diff(want, initial.NewBaseline); diff != "" || initial.Partial {
		t.Fatalf("initial baseline: %s", diff)
	}
	next := f.commit(t, first, map[string]string{"README": "two"})
	f.git(t, "", "update-ref", main, next)
	ff, _ := mirrorSync(t, f, delivery.MirrorPull, scope, initial.NewBaseline, nil)
	checkMirrorActions(t, ff.Applied, map[string]delivery.MirrorRefAction{main: delivery.MirrorFastForward})
	if initial.NewBaseline[main] != first || ff.NewBaseline[main] != next {
		t.Fatal("baseline was mutated or not advanced")
	}

	independent := local.commit(t, next, map[string]string{"private": "local"})
	local.git(t, "", "update-ref", main, independent)
	f.git(t, "", "update-ref", "-d", topic)
	f.git(t, "", "tag", "-f", "-a", "v1", "-m", "reissued", first)
	movedTag := f.git(t, "", "rev-parse", tag)
	f.git(t, "", "update-ref", heads+"topic/new", next)
	stale := []delivery.MirrorForceAction{{Ref: main, Action: delivery.MirrorDiverged, SourceOID: next, TargetOID: next},
		{Ref: tag, Action: delivery.MirrorTagChanged, SourceOID: movedTag, TargetOID: first}, {Ref: topic, Action: delivery.MirrorDelete, TargetOID: next}}
	partial, recovery := mirrorSync(t, f, delivery.MirrorPull, scope, ff.NewBaseline, stale)
	checkMirrorActions(t, partial.Applied, map[string]delivery.MirrorRefAction{heads + "topic/new": delivery.MirrorCreate})
	checkMirrorActions(t, partial.Blocked, map[string]delivery.MirrorRefAction{
		main: delivery.MirrorDiverged, topic: delivery.MirrorDelete, tag: delivery.MirrorTagChanged,
	})
	if !partial.Partial || partial.NewBaseline[main] != next || partial.NewBaseline[tag] != tagOID || partial.NewBaseline[topic] != first {
		t.Fatalf("blocked baseline advanced: %+v", partial)
	}
	approved := map[string]string{main: independent, topic: first, tag: tagOID}
	for name, old := range approved {
		if local.git(t, "", "rev-parse", name) != old || f.git(t, "", "--git-dir="+recovery, "rev-parse", name) != old {
			t.Errorf("lost original %s", name)
		}
	}
	var actions []delivery.MirrorForceAction
	for _, ref := range partial.Blocked {
		actions = append(actions, ref.ForceAction())
	}
	forced, recovery := mirrorSync(t, f, delivery.MirrorPull, scope, partial.NewBaseline, actions)
	if forced.Partial || len(forced.Applied) != 3 || forced.NewBaseline[main] != next || forced.NewBaseline[tag] != movedTag ||
		forced.NewBaseline[topic] != "" || f.git(t, "", "--git-dir="+recovery, "rev-parse", main) != independent {
		t.Fatalf("approved changes %+v", forced)
	}
	for _, ref := range forced.Applied {
		if !ref.ApprovedForce || ref.TargetOID != approved[ref.Name] {
			t.Errorf("missing force record: %+v", ref)
		}
	}
	if names := local.git(t, "", "for-each-ref", "--format=%(refname)"); names != main+"\n"+heads+"topic/new\n"+tag {
		t.Errorf("leaked private or unselected refs: %s", names)
	}
	rewritten := f.commit(t, "", map[string]string{"other": "unrelated"})
	f.git(t, "", "update-ref", main, rewritten)
	blocked, _ := mirrorSync(t, f, delivery.MirrorPull, scope, forced.NewBaseline, nil)
	checkMirrorActions(t, blocked.Blocked, map[string]delivery.MirrorRefAction{main: delivery.MirrorNonFastForward})
	if local.git(t, "", "rev-parse", main) != next {
		t.Error("rewritten history published")
	}
}

func TestPullMirrorApprovalCannotDeleteSource(t *testing.T) {
	t.Parallel()
	remote, local := newMirrorFixture(t)
	const ref = heads + "topic"
	first := remote.commit(t, "", map[string]string{"a": "first"})
	remote.git(t, "", "update-ref", ref, first)
	initial, _ := mirrorSync(t, remote, delivery.MirrorPull, delivery.MirrorScope{}, nil, nil)
	rewrite := remote.commit(t, "", map[string]string{"b": "rewrite"})
	remote.git(t, "", "update-ref", ref, rewrite)
	blocked, _ := mirrorSync(t, remote, delivery.MirrorPull, delivery.MirrorScope{}, initial.NewBaseline, nil)
	if len(blocked.Blocked) != 1 || blocked.Blocked[0].Action != delivery.MirrorNonFastForward {
		t.Fatal(blocked)
	}
	remote.git(t, "", "update-ref", "-d", ref)
	result, _ := mirrorSync(t, remote, delivery.MirrorPull, delivery.MirrorScope{}, blocked.NewBaseline, []delivery.MirrorForceAction{blocked.Blocked[0].ForceAction()})
	if !result.Partial || len(result.Blocked) != 1 || result.Blocked[0].Action != delivery.MirrorDelete || local.git(t, "", "rev-parse", ref) != first {
		t.Fatal("an overwrite approval deleted the branch", result)
	}
}

func TestMirrorApprovalAndBranchProtection(t *testing.T) {
	t.Parallel()
	const ref = heads + "protected"
	reviewed := delivery.MirrorRefPlan{Name: ref, Action: delivery.MirrorNonFastForward, SourceOID: "old-source", TargetOID: "old-target", BlockedReason: "history rewrite"}
	guard := MirrorGuard{Actor: "actor", Approvals: []delivery.MirrorForceAction{reviewed.ForceAction()}}
	for _, tc := range []struct {
		name   string
		change delivery.MirrorRefPlan
		rule   delivery.ProtectionRule
		reason string
	}{
		{"source advanced", delivery.MirrorRefPlan{Name: ref, Action: delivery.MirrorNonFastForward, SourceOID: "new-source", TargetOID: "old-target", BlockedReason: "rewrite"}, delivery.ProtectionRule{}, "approval_changed"},
		{"source deleted", delivery.MirrorRefPlan{Name: ref, Action: delivery.MirrorDelete, TargetOID: "old-target", BlockedReason: "delete"}, delivery.ProtectionRule{}, "approval_changed"},
		{"action changed", delivery.MirrorRefPlan{Name: ref, Action: delivery.MirrorDiverged, SourceOID: "old-source", TargetOID: "old-target", BlockedReason: "diverged"}, delivery.ProtectionRule{}, "approval_changed"},
		{"creation", delivery.MirrorRefPlan{Name: ref, Action: delivery.MirrorCreate, SourceOID: "new"}, delivery.ProtectionRule{RequirePullRequest: true}, "protection_rule"},
		{"fast forward", delivery.MirrorRefPlan{Name: ref, Action: delivery.MirrorFastForward, SourceOID: "new", TargetOID: "old"}, delivery.ProtectionRule{RequirePullRequest: true}, "protection_rule"},
		{"force", reviewed, delivery.ProtectionRule{DenyForcePush: true}, "protection_rule"},
		{"deletion", delivery.MirrorRefPlan{Name: ref, Action: delivery.MirrorDelete, TargetOID: "old", BlockedReason: "delete"}, delivery.ProtectionRule{DenyDelete: true}, "protection_rule"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := delivery.MirrorSyncPlan{Direction: delivery.MirrorPull}
			current := guard
			if tc.change.BlockedReason == "" {
				plan.SafeChanges = []delivery.MirrorRefPlan{tc.change}
			} else {
				plan.BlockedChanges = []delivery.MirrorRefPlan{tc.change}
			}
			if tc.reason == "protection_rule" {
				current.Approvals = []delivery.MirrorForceAction{tc.change.ForceAction()}
			}
			tc.rule.Pattern = "protected"
			var result delivery.MirrorSyncResult
			updates := mirrorUpdates(&result, plan, current, []delivery.ProtectionRule{tc.rule}, "main")
			if len(updates) != 0 || !result.Partial || len(result.Blocked) != 1 || result.Blocked[0].BlockedReason != tc.reason {
				t.Fatal(updates, result)
			}
		})
	}
}

func TestPullMirrorAtomicRace(t *testing.T) {
	t.Parallel()
	f, local := newMirrorFixture(t)
	const main = heads + "main"
	first := f.commit(t, "", map[string]string{"a": "one"})
	f.git(t, "", "update-ref", main, first)
	initial, _ := mirrorSync(t, f, delivery.MirrorPull, delivery.MirrorScope{}, nil, nil)
	next := f.commit(t, first, map[string]string{"a": "two"})
	f.git(t, "", "update-ref", main, next)
	f.git(t, "", "update-ref", heads+"new", next)
	independent := local.commit(t, first, map[string]string{"b": "new local tip"})
	advance := func() {
		if err := f.command(t.Context(), "-c", "core.hooksPath=/dev/null", "--git-dir="+local.source,
			"update-ref", main, independent, first).Run(); err != nil {
			t.Error(err)
		}
	}
	f.onFetch.Store(&advance)
	op := id.NewOperation().String()
	result, err := f.SyncPullMirror(t.Context(), f.repo, op, f.locator, delivery.MirrorScope{}, initial.NewBaseline, f.auth, f.policy, MirrorGuard{})
	if err == nil || len(result.Applied) != 0 || result.NewBaseline[main] != first ||
		local.git(t, "", "for-each-ref", "--format=%(objectname)") != independent {
		t.Fatalf("stale transaction changed refs %+v: %v", result, err)
	}
	if _, err = os.Stat(filepath.Join(f.root, "staging", op)); !errors.Is(err, os.ErrNotExist) {
		t.Error("left staging after ref race")
	}
}

func TestPushMirror(t *testing.T) {
	t.Parallel()
	f, local := newMirrorFixture(t)
	const main = heads + "main"
	first := local.commit(t, "", map[string]string{"a": "one"})
	local.git(t, "", "update-ref", main, first)
	local.git(t, "", "tag", "-a", "v1", "-m", "signed off")
	tag := local.git(t, "", "rev-parse", tags+"v1")
	_, err := f.SyncPushMirror(t.Context(), f.repo, id.NewOperation().String(), f.locator, delivery.MirrorScope{},
		nil, f.auth, delivery.OutboundPolicy{}, MirrorGuard{})
	if err == nil || !strings.Contains(err.Error(), "outbound policy") || f.requests.Load() != 0 {
		t.Fatalf("default policy allowed loopback: %v", err)
	}
	initial, _ := mirrorSync(t, f, delivery.MirrorPush, delivery.MirrorScope{}, nil, nil)
	checkMirrorActions(t, initial.Applied, map[string]delivery.MirrorRefAction{main: delivery.MirrorCreate, tags + "v1": delivery.MirrorCreate})
	if f.git(t, "", "rev-parse", main) != first || f.git(t, "", "rev-parse", tags+"v1") != tag {
		t.Fatal("initial remote tips differ")
	}
	next := local.commit(t, first, map[string]string{"a": "next"})
	local.git(t, "", "update-ref", main, next)
	ff, _ := mirrorSync(t, f, delivery.MirrorPush, delivery.MirrorScope{}, initial.NewBaseline, nil)
	checkMirrorActions(t, ff.Applied, map[string]delivery.MirrorRefAction{main: delivery.MirrorFastForward})
	if ff.NewBaseline[main] != next || f.git(t, "", "rev-parse", main) != next {
		t.Fatal("remote did not advance")
	}

	diverged := f.commit(t, next, map[string]string{"independent": "other team"})
	f.git(t, "", "update-ref", main, diverged)
	blocked, recovery := mirrorSync(t, f, delivery.MirrorPush, delivery.MirrorScope{}, ff.NewBaseline, []delivery.MirrorForceAction{{Ref: main, Action: delivery.MirrorDiverged, SourceOID: next, TargetOID: next}})
	checkMirrorActions(t, blocked.Blocked, map[string]delivery.MirrorRefAction{main: delivery.MirrorDiverged})
	if len(blocked.Applied) != 0 || blocked.NewBaseline[main] != next || f.git(t, "", "rev-parse", main) != diverged ||
		f.git(t, "", "--git-dir="+recovery, "rev-parse", main) != diverged {
		t.Fatal("lost independent remote history")
	}
	local.git(t, "", "tag", "-d", "v1")
	forced, recovery := mirrorSync(t, f, delivery.MirrorPush, delivery.MirrorScope{}, blocked.NewBaseline,
		[]delivery.MirrorForceAction{blocked.Blocked[0].ForceAction(), {Ref: tags + "v1", Action: delivery.MirrorDelete, TargetOID: tag}})
	if forced.Partial || len(forced.Applied) != 2 || !forced.Applied[0].ApprovedForce || !forced.Applied[1].ApprovedForce ||
		f.git(t, "", "for-each-ref", "--format=%(objectname)") != next || f.git(t, "", "--git-dir="+recovery, "rev-parse", tags+"v1") != tag {
		t.Fatalf("approved overwrite or tag deletion: %+v", forced)
	}
	again, _ := mirrorSync(t, f, delivery.MirrorPush, delivery.MirrorScope{}, nil, nil)
	if len(again.Applied) != 0 || again.Partial || again.NewBaseline[main] != next {
		t.Fatalf("agreement did not establish a baseline: %+v", again)
	}
}

func TestPushMirrorLeases(t *testing.T) {
	t.Parallel()
	f, local := newMirrorFixture(t)
	const main, create, safe = heads + "main", heads + "new", heads + "other"
	old := local.commit(t, "", map[string]string{"a": "one"})
	middle := local.commit(t, old, map[string]string{"a": "middle"})
	next := local.commit(t, middle, map[string]string{"a": "three"})
	for _, name := range []string{main, create, safe} {
		local.git(t, "", "update-ref", name, next)
	}
	f.git(t, "", "fetch", "--no-tags", local.source, old+":"+main, middle)

	// Both intervening writes are ancestors of the push. An ordinary fast-forward
	// push would succeed here, so only the old-value and empty leases can reject it.
	var advanced atomic.Bool
	base := filepath.Dir(f.source)
	backend := cgi.Handler{Path: f.Storage.git, Args: []string{"http-backend"}, Dir: base, Env: []string{
		"GIT_HTTP_EXPORT_ALL=1", "GIT_PROJECT_ROOT=" + base, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("service") == "git-receive-pack" && advanced.CompareAndSwap(false, true) {
			for _, name := range []string{main, create} {
				cmd := f.command(r.Context(), "-c", "core.hooksPath=/dev/null", "--git-dir="+f.source, "update-ref", name, middle)
				if err := cmd.Run(); err != nil {
					t.Error(err)
				}
			}
		}
		backend.ServeHTTP(w, r)
	}))
	defer server.Close()
	locator, err := delivery.ParseRemoteLocator(server.URL + "/Origin.git")
	if err != nil {
		t.Fatal(err)
	}
	result, err := f.SyncPushMirror(t.Context(), f.repo, id.NewOperation().String(), locator, delivery.MirrorScope{},
		map[string]string{main: old}, f.auth, f.policy, MirrorGuard{})
	if !advanced.Load() || !errors.Is(err, ErrRefChanged) || !result.Partial || result.NewBaseline[main] != old ||
		result.NewBaseline[create] != "" || len(result.Blocked) != 2 || result.NewBaseline[safe] != next {
		t.Fatalf("unreconciled lease rejection: %+v %v", result, err)
	}
	checkMirrorActions(t, result.Applied, map[string]delivery.MirrorRefAction{safe: delivery.MirrorCreate})
	if f.git(t, "", "rev-parse", main) != middle || f.git(t, "", "rev-parse", create) != middle {
		t.Fatal("overwrote an intervening fast-forward or creation")
	}
}

func TestPushMirrorMissingLFS(t *testing.T) {
	t.Parallel()
	f, local := newMirrorFixture(t)
	body := strings.Repeat("x", 456)
	oid := digest([]byte(body))
	pointer := "version https://git-lfs.github.com/spec/v1\noid sha256:" + oid + "\nsize 456\n"
	first := local.commit(t, "", map[string]string{"asset": pointer})
	next := local.commit(t, first, map[string]string{"other": "gone at the tip"})
	local.git(t, "", "update-ref", heads+"media", next)
	main := local.commit(t, "", map[string]string{"public": "safe"})
	local.git(t, "", "update-ref", heads+"main", main)
	local.git(t, "", "tag", "excluded", next)
	blocked, _ := mirrorSync(t, f, delivery.MirrorPush, delivery.MirrorScope{}, nil, nil)
	want := []delivery.LFSPointerRef{{CommitOID: first, Path: "asset", OID: oid, Size: 456}}
	if diff := cmp.Diff(want, blocked.MissingLFS); diff != "" || !blocked.Partial || f.requests.Load() != 0 || len(blocked.Applied) != 0 {
		t.Fatalf("missing asset reached the network: %+v, %s", blocked, diff)
	}
	scope := delivery.MirrorScope{AllowedBranches: []string{"main"}}
	result, _ := mirrorSync(t, f, delivery.MirrorPush, scope, nil, nil)
	if result.Partial || len(result.MissingLFS) != 0 || f.git(t, "", "for-each-ref", "--format=%(refname)") != heads+"main" {
		t.Fatalf("unrelated history blocked a scoped push: %+v", result)
	}
	if err := f.PutLFSObject(t.Context(), f.repo, oid, 456, strings.NewReader(body), 0, nil); err != nil {
		t.Fatal(err)
	}
	completed, _ := mirrorSync(t, f, delivery.MirrorPush, delivery.MirrorScope{}, result.NewBaseline, nil)
	if completed.Partial || len(completed.MissingLFS) != 0 || f.git(t, "", "rev-parse", heads+"media") != next {
		t.Fatalf("repaired LFS history did not resume: %+v", completed)
	}
}

func TestPushMirrorSourceObjectCannotNameAnotherBranch(t *testing.T) {
	t.Parallel()
	f, local := newMirrorFixture(t)
	tip := local.commit(t, "", map[string]string{"public": "selected"})
	other := local.commit(t, "", map[string]string{"private": "outside scope"})
	local.git(t, "", "update-ref", heads+"main", tip)
	local.git(t, "", "update-ref", heads+tip, other)
	scope := delivery.MirrorScope{AllowedBranches: []string{"main"}}
	result, _ := mirrorSync(t, f, delivery.MirrorPush, scope, nil, nil)
	if result.Partial || f.git(t, "", "rev-parse", heads+"main") != tip {
		t.Fatalf("a ref named like an object redirected the push: %+v", result)
	}
}

func TestPullMirrorStagingOwnershipAndSourceDrift(t *testing.T) {
	t.Parallel()
	f, local := newMirrorFixture(t)
	const main = heads + "main"
	first := f.commit(t, "", map[string]string{"a": "one"})
	next := f.commit(t, first, map[string]string{"a": "two"})
	f.git(t, "", "update-ref", main, first)
	op := id.NewOperation().String()
	stage := filepath.Join(f.root, "staging", op)
	if err := os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{op, "../repositories"} {
		_, err := f.SyncPullMirror(t.Context(), f.repo, invalid, f.locator, delivery.MirrorScope{}, nil, f.auth, f.policy, MirrorGuard{})
		if err == nil || f.requests.Load() != 0 {
			t.Fatalf("unsafe operation accepted %q", invalid)
		}
	}
	if _, err := os.Stat(stage); err != nil {
		t.Fatal("removed another operation's staging area")
	}
	advance := func() {
		cmd := f.command(t.Context(), "-c", "core.hooksPath=/dev/null", "--git-dir="+f.source, "update-ref", main, next, first)
		if err := cmd.Run(); err != nil {
			t.Error(err)
		}
	}
	f.onFetch.Store(&advance)
	result, err := f.SyncPullMirror(t.Context(), f.repo, id.NewOperation().String(), f.locator, delivery.MirrorScope{}, nil, f.auth, f.policy, MirrorGuard{})
	if !errors.Is(err, ErrRefChanged) || len(result.Applied) != 0 || local.git(t, "", "for-each-ref") != "" {
		t.Fatalf("moving source was published: %+v %v", result, err)
	}
}

func TestPullMirrorMissingLFS(t *testing.T) {
	t.Parallel()
	f, local := newMirrorFixture(t)
	first := f.commit(t, "", map[string]string{"README": "one"})
	f.git(t, "", "update-ref", heads+"main", first)
	initial, _ := mirrorSync(t, f, delivery.MirrorPull, delivery.MirrorScope{}, nil, nil)
	oid := digest([]byte("abc"))
	next := f.commit(t, first, map[string]string{"asset": "version https://git-lfs.github.com/spec/v1\noid sha256:" + oid + "\nsize 3\n"})
	f.git(t, "", "update-ref", heads+"main", next)
	result, _ := mirrorSync(t, f, delivery.MirrorPull, delivery.MirrorScope{}, initial.NewBaseline, nil)
	if !result.Partial || len(result.MissingLFS) != 1 || result.MissingLFS[0].OID != oid || len(result.Applied) != 0 || local.git(t, "", "rev-parse", heads+"main") != first {
		t.Fatalf("incomplete mirror: %+v", result)
	}
	path := filepath.Join(f.root, "lfs", f.repo.ID, oid[:2], oid[2:4], oid)
	putBackupFile(t, path, "xyz")
	result, _ = mirrorSync(t, f, delivery.MirrorPull, delivery.MirrorScope{}, initial.NewBaseline, nil)
	if !result.Partial || len(result.MissingLFS) != 1 || local.git(t, "", "rev-parse", heads+"main") != first {
		t.Fatal("same-size corruption passed mirror admission", result)
	}
}

func TestMirrorRechecksImmediatelyBeforePublication(t *testing.T) {
	for _, direction := range []delivery.MirrorDirection{delivery.MirrorPull, delivery.MirrorPush} {
		t.Run(string(direction), func(t *testing.T) {
			t.Parallel()
			f, local := newMirrorFixture(t)
			source, target, sync := f, local, f.SyncPullMirror
			if direction == delivery.MirrorPush {
				source, target, sync = local, f, f.SyncPushMirror
			}
			tip := source.commit(t, "", map[string]string{"a": "a"})
			source.git(t, "", "update-ref", heads+"main", tip)
			denied := delivery.RepositoryRestoring()
			checks := 0
			guard := MirrorGuard{Recheck: func(context.Context) ([]delivery.ProtectionRule, error) {
				checks++
				if checks == 1 {
					return nil, nil
				}
				if direction == delivery.MirrorPull && target.git(t, "", "cat-file", "-t", tip) != "commit" {
					t.Fatal("object import did not precede final check")
				}
				return nil, denied
			}}
			_, err := sync(t.Context(), f.repo, id.NewOperation().String(), f.locator, delivery.MirrorScope{}, nil, f.auth, f.policy, guard)
			if !errors.Is(err, denied) || checks != 2 || target.git(t, "", "for-each-ref", "--format=%(refname)") != "" {
				t.Fatal(checks, err)
			}
		})
	}
}

func TestMirrorApprovalDigest(t *testing.T) {
	t.Parallel()
	a := delivery.MirrorRefPlan{Name: heads + "a", Action: delivery.MirrorDiverged, SourceOID: "a", TargetOID: "b"}
	b := delivery.MirrorRefPlan{Name: heads + "b", Action: delivery.MirrorDelete, TargetOID: "c"}
	digest := func(blocked ...delivery.MirrorRefPlan) string {
		return delivery.MirrorSyncResult{Blocked: blocked}.ReportDigest()
	}
	reviewed := digest(a, b)
	if len(reviewed) != 64 || digest(b, a) != reviewed || digest(a) == reviewed {
		t.Fatal("digest must cover the entire report independently of order")
	}
	for _, change := range []func(*delivery.MirrorRefPlan){
		func(p *delivery.MirrorRefPlan) { p.Name = heads + "other" },
		func(p *delivery.MirrorRefPlan) { p.Action = delivery.MirrorNonFastForward },
		func(p *delivery.MirrorRefPlan) { p.SourceOID = "new-source" },
		func(p *delivery.MirrorRefPlan) { p.TargetOID = "new-target" },
	} {
		modified := a
		change(&modified)
		if digest(modified, b) == reviewed {
			t.Fatalf("change did not invalidate approval: %+v", modified)
		}
	}
}
