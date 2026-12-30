package gitexec

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/crypto/ssh"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
)

type remoteFixture struct {
	*Storage
	repo     delivery.Repository
	source   string
	locator  delivery.RemoteLocator
	policy   delivery.OutboundPolicy
	auth     delivery.RemoteAuth
	requests atomic.Int32
	redirect atomic.Bool
	onFetch  atomic.Pointer[func()]
}

func (f *remoteFixture) git(t *testing.T, input string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), f.Storage.git, args...)
	cmd.Dir = f.source
	cmd.Env = []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.org", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.org"}
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %s %v", args, out, err)
	}
	return strings.TrimSpace(string(out))
}

func (f *remoteFixture) commit(t *testing.T, parent string, files map[string]string) string {
	t.Helper()
	var tree strings.Builder
	for name, contents := range files {
		oid := f.git(t, contents, "hash-object", "-w", "--stdin")
		tree.WriteString("100644 blob " + oid + "\t" + name + "\x00")
	}
	args := []string{"commit-tree", f.git(t, tree.String(), "mktree", "-z")}
	if parent != "" {
		args = append(args, "-p", parent)
	}
	return f.git(t, "fixture\n", args...)
}

func newRemoteFixture(t *testing.T, format string, auth delivery.RemoteAuth) *remoteFixture {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "store")
	if err := Initialize(root); err != nil {
		t.Fatal(err)
	}
	s, err := Open(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	f := &remoteFixture{Storage: s, source: filepath.Join(base, "Origin.git"), auth: auth,
		repo: delivery.Repository{ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String(), DefaultBranch: "main"}}
	if err = os.Mkdir(f.source, 0700); err != nil {
		t.Fatal(err)
	}
	f.git(t, "", "init", "--bare", "--initial-branch=main", "--template=", "--object-format="+format)
	backend := cgi.Handler{Path: s.git, Args: []string{"http-backend"}, Dir: base, Env: []string{"GIT_HTTP_EXPORT_ALL=1", "GIT_PROJECT_ROOT=" + base, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.requests.Add(1)
		if f.redirect.Load() {
			http.Redirect(w, r, "/redirected", http.StatusTemporaryRedirect)
			return
		}
		if user, token, ok := r.BasicAuth(); f.auth.Token != "" && (!ok || user != f.auth.Username || token != f.auth.Token) {
			w.Header().Set("WWW-Authenticate", `Basic realm="Git"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodPost && f.onFetch.Load() != nil {
			body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
			if err != nil {
				t.Error(err)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			if bytes.Contains(body, []byte("want ")) {
				// Advance the source only after upload-pack has selected the old commit.
				if fn := f.onFetch.Swap(nil); fn != nil {
					defer (*fn)()
				}
			}
		}
		backend.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	ca := filepath.Join(base, "test.pem")
	if err = os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	f.locator, err = delivery.ParseRemoteLocator(server.URL + "/Origin.git")
	if err != nil {
		t.Fatal(err)
	}
	f.policy = delivery.OutboundPolicy{AllowLoopbackForTest: true, TestCAFile: ca}
	return f
}

func (f *remoteFixture) stage(t *testing.T, selection delivery.ImportSelection) delivery.ImportVerification {
	t.Helper()
	v, err := f.StageImport(t.Context(), id.NewOperation().String(), f.repo, f.locator, selection, f.auth, f.policy)
	if err != nil {
		t.Fatal(err)
	}
	if !v.FsckPassed {
		t.Fatal("missing integrity check")
	}
	return v
}

func TestRemoteHTTPSImport(t *testing.T) {
	t.Parallel()
	f := newRemoteFixture(t, "sha1", delivery.RemoteAuth{Username: "reader", Token: "secret-$' %token"})
	ctx := t.Context()
	tip := f.commit(t, "", map[string]string{
		"README.md":   "hello\n",
		".gitmodules": "[submodule \"lib.a\"]\n path = deps/a\n url = https://example.org/A.git\n[submodule \"relative\"]\n path = deps/b\n url = ../B.git\n[include]\n path = /missing/never-read\n",
		".lfsconfig":  "[lfs]\n url = http://127.0.0.1/never\n",
	})
	f.git(t, "", "update-ref", "refs/heads/main", tip)
	f.git(t, "", "branch", "feature/Case")
	f.git(t, "", "tag", "light")
	f.git(t, "", "tag", "-a", "release", "-m", "release")
	tag := f.git(t, "", "rev-parse", "refs/tags/release")
	for _, name := range []string{"refs/pull/1/head", "refs/merge-requests/7/head", "refs/notes/custom"} {
		f.git(t, "", "update-ref", name, tip)
	}
	if _, err := f.ProbeRemote(ctx, f.locator, f.auth, delivery.OutboundPolicy{}); err == nil || f.requests.Load() != 0 || !strings.Contains(err.Error(), "outbound policy") {
		t.Fatalf("loopback escaped policy: %v", err)
	}
	bad := f.auth
	bad.Token = "unique-secret"
	if _, err := f.ProbeRemote(ctx, f.locator, bad, f.policy); err == nil || strings.Contains(err.Error(), bad.Token) {
		t.Fatalf("bad credential error: %v", err)
	}
	p, err := f.ProbeRemote(ctx, f.locator, f.auth, f.policy)
	if err != nil {
		t.Fatal(err)
	}
	want := delivery.RemoteProbeResult{Locator: f.locator, DefaultBranch: "main", ObjectFormat: "sha1", SkippedInternalRefCount: 3,
		Branches: []delivery.RemoteRef{{Name: "refs/heads/feature/Case", OID: tip}, {Name: "refs/heads/main", OID: tip}},
		Tags:     []delivery.RemoteRef{{Name: "refs/tags/light", OID: tip}, {Name: "refs/tags/release", OID: tag, PeeledOID: tip, IsAnnotatedTag: true}}}
	if diff := cmp.Diff(want, p); diff != "" {
		t.Fatal(diff)
	}
	selection := delivery.ImportSelection{Snapshot: &p, Branches: []string{"main"}, Tags: []string{"refs/tags/release"}}
	v := f.stage(t, selection)
	if !v.ReadyToPublish || len(v.ImportedBranches) != 1 || len(v.ImportedTags) != 1 || v.ImportedTags[0] != p.Tags[1] {
		t.Fatalf("verification %+v", v)
	}
	wantModules := []delivery.SubmoduleRef{{CommitOID: tip, Path: "deps/a", URL: "https://example.org/A.git"}, {CommitOID: tip, Path: "deps/b", URL: "../B.git"}}
	if diff := cmp.Diff(wantModules, v.Submodules); diff != "" {
		t.Fatal(diff)
	}
	other := f.repo
	other.WorkspaceID = id.NewWorkspace().String()
	if err = f.PublishStagedImport(ctx, v.OperationID, other); err == nil {
		t.Fatal("changed workspace accepted")
	}
	stage := filepath.Join(f.root, "staging", v.OperationID)
	f.git(t, "", "--git-dir="+stage, "update-ref", heads+"unexpected", tip)
	if err = f.PublishStagedImport(ctx, v.OperationID, f.repo); err == nil {
		t.Fatal("modified refs accepted after verification")
	}
	f.git(t, "", "--git-dir="+stage, "update-ref", "-d", heads+"unexpected")
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err = f.PublishStagedImport(canceled, v.OperationID, f.repo); !errors.Is(err, context.Canceled) {
		t.Fatalf("publish after cancellation: %v", err)
	}
	if _, err = f.Refs(ctx, f.repo); err == nil {
		t.Fatal("staging already visible")
	}
	if _, err = f.StageImport(ctx, v.OperationID, f.repo, f.locator, selection, f.auth, f.policy); err == nil {
		t.Fatal("existing staging overwritten")
	}
	second := f.stage(t, delivery.ImportSelection{})
	if !second.ReadyToPublish || len(second.ImportedTags) != 2 || len(second.ImportedBranches) != 2 {
		t.Fatalf("full import %+v", second)
	}
	if err = f.PublishStagedImport(ctx, v.OperationID, f.repo); err != nil {
		t.Fatal(err)
	}
	if err = f.PublishStagedImport(ctx, second.OperationID, f.repo); err == nil {
		t.Fatal("existing target overwritten")
	}
	if err = f.CleanupStaging(second.OperationID); err != nil {
		t.Fatal(err)
	}
	refs, err := f.Refs(ctx, f.repo)
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff([]delivery.Ref{{Name: heads + "main", OID: tip}, {Name: tags + "release", OID: tag}}, refs); diff != "" {
		t.Fatal(diff)
	}
	if got, err := f.ResolveCommit(ctx, f.repo, "release"); err != nil || got != tip {
		t.Fatalf("tag %s, %v", got, err)
	}
	dst, _ := f.path(f.repo)
	for _, path := range []string{"config", "solomast-id", "solomast-import-ready"} {
		data, err := os.ReadFile(filepath.Join(dst, path))
		if err != nil || bytes.Contains(data, []byte(f.auth.Token)) || bytes.Contains(data, []byte(f.locator.Host)) {
			t.Errorf("unsafe %s", path)
		}
	}
	if _, err = os.Stat(filepath.Join(f.root, "staging", v.OperationID)); !errors.Is(err, os.ErrNotExist) {
		t.Error("stage left behind")
	}
}

func TestRemoteLFSHistoryAndCleanup(t *testing.T) {
	t.Parallel()
	f := newRemoteFixture(t, "sha1", delivery.RemoteAuth{})
	oid := strings.Repeat("ab", 32)
	pointer := "version https://git-lfs.github.com/spec/v1\noid sha256:" + oid + "\nsize 456\n"
	name := "old\tphoto\n1"
	root := f.commit(t, "", map[string]string{name: pointer, "other": strings.Repeat("x", 2<<20), "fake": strings.Repeat("-", 140) + pointer})
	tip := f.commit(t, root, map[string]string{"README": "no pointer at the tip"})
	f.git(t, "", "update-ref", heads+"main", tip)
	f.git(t, "", "tag", "archive", root)
	v := f.stage(t, delivery.ImportSelection{Branches: []string{"main"}})
	if diff := cmp.Diff([]delivery.LFSPointerRef{{CommitOID: root, Path: name, OID: oid, Size: 456}}, v.MissingLFS); diff != "" {
		t.Fatal(diff)
	}
	if v.ReadyToPublish || f.PublishStagedImport(t.Context(), v.OperationID, f.repo) == nil {
		t.Fatal("incomplete import publishable")
	}
	stage := filepath.Join(f.root, "staging", v.OperationID)
	if err := checkRepository(stage, f.repo); err != nil {
		t.Fatal(err)
	}
	sibling := filepath.Join(f.root, "staging", id.NewOperation().String())
	if err := os.Mkdir(sibling, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(sibling, filepath.Join(stage, "external")); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "../repositories", v.OperationID + "/..", f.repo.ID, "opr_" + strings.Repeat("z", 26)} {
		if err := f.CleanupStaging(bad); err == nil {
			t.Errorf("bad cleanup ID %q", bad)
		}
		if err := f.PublishStagedImport(t.Context(), bad, f.repo); err == nil {
			t.Errorf("bad publish ID %q", bad)
		}
		if _, err := f.StageImport(t.Context(), bad, f.repo, f.locator, delivery.ImportSelection{}, f.auth, f.policy); err == nil {
			t.Errorf("bad stage ID %q", bad)
		}
	}
	for range 2 {
		if err := f.CleanupStaging(v.OperationID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(stage); !errors.Is(err, os.ErrNotExist) {
		t.Error("staging retained")
	}
	if _, err := os.Stat(sibling); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(f.root, "staging"), filepath.Join(f.root, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(f.root, "moved"), filepath.Join(f.root, "staging")); err != nil {
		t.Fatal(err)
	}
	if err := f.CleanupStaging(filepath.Base(sibling)); err == nil {
		t.Fatal("followed staging symlink")
	}
}

func TestRemoteDriftDuringFetch(t *testing.T) {
	t.Parallel()
	f := newRemoteFixture(t, "sha256", delivery.RemoteAuth{})
	old := f.commit(t, "", map[string]string{"first": "old"})
	f.git(t, "", "update-ref", heads+"main", old)
	next := f.commit(t, old, map[string]string{"first": "new"})
	f.git(t, "", "update-ref", heads+"next", next)
	f.git(t, "", "tag", "-a", "v1", "-m", "annotated")
	push := func() {
		cmd := exec.CommandContext(t.Context(), f.Storage.git, "push", "--quiet", f.source, "refs/heads/next:refs/heads/main")
		cmd.Dir = f.source
		cmd.Env = []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("advance source: %s %v", out, err)
		}
	}
	f.onFetch.Store(&push)
	v := f.stage(t, delivery.ImportSelection{Branches: []string{"main"}, Tags: []string{"v1"}})
	if v.ObjectFormat != "sha256" || v.ImportedBranches[0].OID != old || v.ImportedTags[0].PeeledOID != old {
		t.Fatal(v)
	}
	if diff := cmp.Diff([]delivery.RefDrift{{Name: heads + "main", ExpectedOID: old, CurrentOID: next}}, v.DriftedRefs); diff != "" {
		t.Fatal(diff)
	}
	if v.ReadyToPublish || f.PublishStagedImport(t.Context(), v.OperationID, f.repo) == nil {
		t.Fatal("drift not blocked")
	}
}

func TestRemoteEmptyAndRedirect(t *testing.T) {
	t.Parallel()
	f := newRemoteFixture(t, "sha1", delivery.RemoteAuth{})
	f.redirect.Store(true)
	if _, err := f.ProbeRemote(t.Context(), f.locator, f.auth, f.policy); err == nil || f.requests.Load() != 1 {
		t.Fatalf("redirect followed: %v", err)
	}
	f.redirect.Store(false)
	if _, err := f.ProbeRemote(t.Context(), f.locator, f.auth, delivery.OutboundPolicy{AllowLoopbackForTest: true}); err == nil {
		t.Fatal("untrusted TLS accepted")
	}
	v := f.stage(t, delivery.ImportSelection{})
	if len(v.ImportedBranches) != 0 || len(v.ImportedTags) != 0 || !v.ReadyToPublish {
		t.Fatal(v)
	}
	if err := f.PublishStagedImport(t.Context(), v.OperationID, f.repo); err != nil {
		t.Fatal(err)
	}
	if got, err := f.Refs(t.Context(), f.repo); err != nil || len(got) != 0 {
		t.Fatalf("empty repo %v %v", got, err)
	}
}

func TestRemoteRejectsUnverifiedRefs(t *testing.T) {
	t.Parallel()
	f := newRemoteFixture(t, "sha1", delivery.RemoteAuth{})
	tip := f.commit(t, "", map[string]string{"data": "safe"})
	f.git(t, "", "update-ref", heads+"main", tip)
	f.git(t, "", "tag", "-a", "release", "-m", "v1")
	p, err := f.ProbeRemote(t.Context(), f.locator, f.auth, f.policy)
	if err != nil {
		t.Fatal(err)
	}
	p.Tags[0].PeeledOID = strings.Repeat("a", 40)
	for _, sel := range []delivery.ImportSelection{
		{Snapshot: &p, Branches: []string{"refs/pull/1/head"}},
		{Snapshot: &p, Tags: []string{"refs/tags/release:refs/heads/main"}},
		{Snapshot: &p, Tags: []string{"release"}},
	} {
		op := id.NewOperation().String()
		v, err := f.StageImport(t.Context(), op, f.repo, f.locator, sel, f.auth, f.policy)
		if err == nil || v.ReadyToPublish {
			t.Error("accepted invalid selection or incorrect peeled OID")
		}
		if _, err := os.Stat(filepath.Join(f.root, "staging", op)); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("unverified data retained")
		}
	}
}

func TestParseRemoteRefs(t *testing.T) {
	t.Parallel()
	oid, peeled := strings.Repeat("a", 64), strings.Repeat("b", 64)
	p, err := parseRemoteRefs(delivery.RemoteLocator{}, "object-format=sha256\n"+peeled+"\trefs/tags/v1^{}\n"+oid+"\trefs/tags/v1\n")
	if err != nil || len(p.Tags) != 1 || p.Tags[0].PeeledOID != peeled || p.ObjectFormat != "sha256" {
		t.Fatalf("%+v %v", p, err)
	}
	for _, bad := range []string{"object-format=unknown\n", oid + "\trefs/heads/foo:bar\n", oid + "\trefs/heads/../bad\n", oid + "\trefs/tags/*\n", "bad\tHEAD\n", oid + "\tHEAD\n" + oid[:40] + "\trefs/heads/main\n"} {
		if _, err := parseRemoteRefs(delivery.RemoteLocator{}, bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func testSSHKey(t *testing.T) (ssh.Signer, []byte) {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(key, "test")
	if err != nil {
		t.Fatal(err)
	}
	return signer, pem.EncodeToMemory(block)
}

func (f *remoteFixture) serveSSH(ctx context.Context, conn net.Conn, config *ssh.ServerConfig) {
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	server, chans, reqs, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	var wg sync.WaitGroup
	wg.Go(func() { ssh.DiscardRequests(reqs) })
	defer func() { _ = server.Close(); wg.Wait() }()
	for session := range chans {
		if session.ChannelType() != "session" {
			_ = session.Reject(ssh.UnknownChannelType, "session required")
			continue
		}
		ch, requests, err := session.Accept()
		if err != nil {
			return
		}
		defer func() { _ = ch.Close() }()
		for req := range requests {
			var payload struct{ Command string }
			if req.Type != "exec" || ssh.Unmarshal(req.Payload, &payload) != nil || payload.Command != "git-upload-pack '/Origin.git'" {
				_ = req.Reply(false, nil)
				continue
			}
			_ = req.Reply(true, nil)
			cmd := exec.CommandContext(ctx, f.Storage.git, "upload-pack", f.source)
			cmd.Env = []string{"PATH=/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null"}
			cmd.Stdin, cmd.Stdout = ch, ch
			if err := cmd.Run(); err != nil {
				return
			}
			_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
			return
		}
	}
}

func TestRemoteSSHIdentity(t *testing.T) {
	t.Parallel()
	f := newRemoteFixture(t, "sha1", delivery.RemoteAuth{})
	tip := f.commit(t, "", map[string]string{"README": "SSH"})
	f.git(t, "", "update-ref", heads+"main", tip)
	host, _ := testSSHKey(t)
	client, private := testSSHKey(t)
	config := &ssh.ServerConfig{PublicKeyCallback: func(conn ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		if conn.User() != "reader" || !bytes.Equal(key.Marshal(), client.PublicKey().Marshal()) {
			return nil, errors.New("wrong identity")
		}
		return nil, nil
	}}
	config.AddHostKey(host)
	ctx := t.Context()
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			wg.Go(func() { f.serveSSH(ctx, conn, config) })
		}
	})
	t.Cleanup(func() { _ = ln.Close(); wg.Wait() })
	l, err := delivery.ParseRemoteLocator("ssh://reader@" + ln.Addr().String() + "/Origin.git")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	line := "[127.0.0.1]:" + port + " " + string(ssh.MarshalAuthorizedKey(host.PublicKey()))
	fingerprint := ssh.FingerprintSHA256(host.PublicKey())
	policy := delivery.OutboundPolicy{AllowLoopbackForTest: true}
	for _, tc := range []struct {
		name, line, fingerprint string
		ok                      bool
	}{
		{"known host", line, "", true},
		{"fingerprint only", "", fingerprint, true},
		{"fingerprint mismatch", line, ssh.FingerprintSHA256(client.PublicKey()), false},
		{"wrong host", strings.Replace(line, "127.0.0.1", "example.org", 1), "", false},
		{"no pin", "", "", false},
		{"changed key", "[127.0.0.1]:" + port + " " + string(ssh.MarshalAuthorizedKey(client.PublicKey())), "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			auth := delivery.RemoteAuth{SSHPrivateKey: private, KnownHostLine: tc.line, HostKeyFingerprint: tc.fingerprint}
			p, err := f.ProbeRemote(t.Context(), l, auth, policy)
			if (err == nil) != tc.ok || tc.ok && (len(p.Branches) != 1 || p.Branches[0].OID != tip) {
				t.Fatalf("probe: %+v %v", p, err)
			}
		})
	}
}

func TestRemoteProcessIsolation(t *testing.T) {
	t.Parallel()
	f := newRemoteFixture(t, "sha1", delivery.RemoteAuth{})
	if _, err := remoteOutput(t.Context(), f.command(t.Context(), "--version"), 4); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("output limit: %v", err)
	}
	// Capture the per-invocation path from inside the child, without inspecting other tests' directories.
	f.Storage.git = filepath.Join(t.TempDir(), "inspect")
	const inspect = `#!/bin/sh
set -eu
test "$GIT_ALLOW_PROTOCOL" = https:ssh
test "$GIT_TERMINAL_PROMPT" = 0
test "$GIT_CONFIG_NOSYSTEM" = 1
test "$GIT_CONFIG_GLOBAL" = /dev/null
case "$*" in
  *secret*) exit 2 ;;
esac
if test -n "${GIT_ASKPASS-}"; then
  test -x "$GIT_ASKPASS"
  test "$("$GIT_ASKPASS" Password)" = "secret-token"
else
  test -s "$SOLOMAST_AUTH/key"
  test -s "$SOLOMAST_AUTH/known_hosts"
fi
printf '%s' "$HOME"
`
	if err := os.WriteFile(f.Storage.git, []byte(inspect), 0700); err != nil {
		t.Fatal(err)
	}
	host, _ := testSSHKey(t)
	sshLoc, err := delivery.ParseRemoteLocator("reader@127.0.0.1:Org/Repo.git")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		l    delivery.RemoteLocator
		auth delivery.RemoteAuth
	}{
		{f.locator, delivery.RemoteAuth{Username: "reader", Token: "secret-token"}},
		{sshLoc, delivery.RemoteAuth{SSHPrivateKey: []byte("secret-key"), KnownHostLine: "127.0.0.1 " + string(ssh.MarshalAuthorizedKey(host.PublicKey()))}},
	} {
		dir, err := f.remoteGit(t.Context(), tc.l, tc.auth, f.policy, nil, "ls-remote", "--symref", "--", tc.l.RedactedURL())
		if err != nil || len(dir) == 0 {
			t.Fatalf("child isolation: %v", err)
		}
		if _, err = os.Stat(string(dir)); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("credential directory retained")
		}
	}
}

func TestPinnedProxyRejectsOtherTargets(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	upstream, err := (&net.ListenConfig{}).Listen(ctx, "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = upstream.Close() }()
	proxy, stop, err := pinnedProxy(ctx, "git.example.org:443", upstream.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	for _, request := range []string{"CONNECT other.example.org:443 HTTP/1.1", "CONNECT git.example.org:80 HTTP/1.1", "GET / HTTP/1.1", "CONNECT git.example.org:443 HTTP/1.1"} {
		conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", strings.TrimPrefix(proxy, "http://"))
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
		if _, err := io.WriteString(conn, request+"\r\nHost: git.example.org:443\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		data := make([]byte, 128)
		n, err := conn.Read(data)
		_ = conn.Close()
		if request == "CONNECT git.example.org:443 HTTP/1.1" {
			if err != nil || !bytes.HasPrefix(data[:n], []byte("HTTP/1.1 200")) {
				t.Fatalf("pinned target unavailable: %q %v", data[:n], err)
			}
		} else if !errors.Is(err, io.EOF) || n != 0 {
			t.Fatalf("unexpected proxy response: %q %v", data[:n], err)
		}
	}
}
