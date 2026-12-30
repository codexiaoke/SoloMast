package gitserver

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
)

type lfsStore struct {
	Store
	repo, other                                 delivery.Repository
	mirror, public, archived, revoked, readOnly atomic.Bool
	replaceCredential, replaceUser, offline     atomic.Bool
}

func (s *lfsStore) ByID(ctx context.Context, ws, _ string) (delivery.Repository, error) {
	return s.ByName(ctx, ws, s.repo.Name)
}
func (s *lfsStore) HasPullMirror(context.Context, delivery.Repository) (bool, error) {
	return s.mirror.Load(), nil
}

func (s *lfsStore) ByName(_ context.Context, ws, name string) (delivery.Repository, error) {
	if s.offline.Load() {
		return delivery.Repository{}, errors.New("sensitive store error")
	}
	if ws != s.repo.WorkspaceID {
		return delivery.Repository{}, delivery.Missing()
	}
	if name == s.other.Name {
		return s.other, nil
	}
	if name != s.repo.Name {
		return delivery.Repository{}, delivery.Missing()
	}
	r := s.repo
	if s.public.Load() {
		r.Visibility = "public"
	}
	if s.archived.Load() {
		now := time.Now()
		r.ArchivedAt = &now
	}
	return r, nil
}

func (s *lfsStore) Authorize(_ context.Context, _ delivery.Repository, kind, fp string, write bool) (delivery.AuthorizedCredential, error) {
	var key delivery.AuthorizedCredential
	if s.revoked.Load() || write && s.readOnly.Load() {
		return key, nil
	}
	if kind == "token" && fp == crypto.HashToken("git-test-token") || kind == "ssh" && fp == "test-fingerprint" {
		key = delivery.AuthorizedCredential{ID: "credential", UserID: "member"}
		if s.replaceCredential.Load() {
			key.ID = "new-credential"
		}
		if s.replaceUser.Load() {
			key.UserID = "new-member"
		}
	}
	return key, nil
}

type lfsFixture struct {
	root  string
	host  *httptest.Server
	s     *Server
	store *lfsStore
	path  string
	base  string
	basic string
}

func newLFSFixture(t *testing.T) *lfsFixture {
	t.Helper()
	ctx := t.Context()
	root := filepath.Join(t.TempDir(), "storage")
	if err := gitexec.Initialize(root); err != nil {
		t.Fatal(err)
	}
	disk, err := gitexec.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	r := delivery.Repository{ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String(), Name: "test",
		DefaultBranch: "main", Visibility: "private", State: "provisioning"}
	if err = disk.Prepare(ctx, r); err != nil {
		t.Fatal(err)
	}
	r.State = "ready"
	store := &lfsStore{repo: r, other: r}
	store.other.ID, store.other.Name = id.NewRepository(), "other"
	server := New(store, disk)
	t.Cleanup(server.cancelReads)
	host := httptest.NewUnstartedServer(nil)
	base := "https://" + host.Listener.Addr().String()
	host.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		server.ServeLFSHTTP(w, req, base+"/")
	})
	host.StartTLS()
	host.Client().Timeout = 10 * time.Second
	t.Cleanup(host.Close)
	path := "/" + r.WorkspaceID + "/" + r.Name + ".git"
	return &lfsFixture{root: root, host: host, s: server, store: store, path: path, base: base + path + lfsObjects,
		basic: "Basic " + base64.StdEncoding.EncodeToString([]byte("git:git-test-token"))}
}

func (f *lfsFixture) send(t *testing.T, method, href, auth, body string, want int) string {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, href, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "attacker.invalid"
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", lfsMediaType+"; charset=utf-8")
	}
	if method == http.MethodPut {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	res, err := f.host.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil || res.StatusCode != want || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("%s %s: got %d, want %d, read error %v", method, href, res.StatusCode, want, err)
	}
	if want == 401 && res.Header.Get("LFS-Authenticate") == "" {
		t.Fatal("missing LFS challenge")
	}
	if want == 200 && method == http.MethodGet {
		if res.Header.Get("Content-Type") != "application/octet-stream" || res.ContentLength != int64(len(data)) {
			t.Fatal("invalid transfer headers")
		}
	} else if res.Header.Get("Content-Type") != lfsMediaType {
		t.Fatal("invalid LFS response type")
	}
	if strings.Contains(string(data), "sensitive") || strings.Contains(string(data), "git-test-token") {
		t.Fatal("leaked private data")
	}
	return string(data)
}

func lfsSpec(body string) delivery.LFSObjectSpec {
	return delivery.LFSObjectSpec{OID: fmt.Sprintf("%x", sha256.Sum256([]byte(body))), Size: int64(len(body))}
}

func (f *lfsFixture) batch(t *testing.T, op, auth string, status int, specs ...delivery.LFSObjectSpec) []delivery.LFSBatchObject {
	t.Helper()
	data, err := json.Marshal(delivery.LFSBatchRequest{Operation: op, Objects: specs,
		Transfers: []string{"basic"}, Ref: &delivery.LFSRef{Name: "refs/heads/main"}})
	if err != nil {
		t.Fatal(err)
	}
	body := f.send(t, "POST", f.base+"batch", auth, string(data), status)
	if status != 200 {
		return nil
	}
	var result delivery.LFSBatchResponse
	if err := json.Unmarshal([]byte(body), &result); err != nil || result.Transfer != "basic" || len(result.Objects) != len(specs) {
		t.Fatalf("invalid batch response: %v", err)
	}
	for i, obj := range result.Objects {
		if obj.OID != specs[i].OID || obj.Size != specs[i].Size || obj.Actions != nil && !obj.Authenticated {
			t.Fatalf("unexpected object at index %d", i)
		}
	}
	return result.Objects
}

func (f *lfsFixture) commitPointer(t *testing.T, spec delivery.LFSObjectSpec) string {
	t.Helper()
	ctx, r := t.Context(), f.store.repo
	root, err := f.s.disk.ApplyWebCommit(ctx, r, editRequest("main", "", delivery.FileOperation{Kind: delivery.FileCreate, Path: "README", Content: []byte("root")}))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.s.disk.CreateBranch(ctx, r, "assets", "main"); err != nil {
		t.Fatal(err)
	}
	pointer := fmt.Sprintf("version https://git-lfs.github.com/spec/v1\noid sha256:%s\nsize %d\n", spec.OID, spec.Size)
	req := editRequest("assets", root.CommitOID, delivery.FileOperation{Kind: delivery.FileCreate, Path: "asset.bin", Content: []byte(pointer)})
	result, err := f.s.disk.ApplyWebCommit(ctx, r, req)
	if err != nil {
		t.Fatal(err)
	}
	return result.CommitOID
}

func actionAuth(t *testing.T, action *delivery.LFSAction, href string) string {
	t.Helper()
	if action == nil || action.Href != href || action.ExpiresIn != 300 || !strings.HasPrefix(action.Header["Authorization"], "Bearer ") {
		t.Fatalf("invalid action for %s", href)
	}
	return action.Header["Authorization"]
}

func TestLFSBasicTransfer(t *testing.T) {
	t.Parallel()
	f := newLFSFixture(t)
	const body = "asset\x00bytes"
	spec := lfsSpec(body)
	href := f.base + spec.OID
	verify := fmt.Sprintf(`{"oid":%q,"size":%d}`, spec.OID, spec.Size)
	f.batch(t, "download", "", 401, spec)
	f.batch(t, "upload", "", 401, spec)
	f.send(t, "GET", href, "", "", 401)
	f.send(t, "POST", f.base+"verify", f.basic, verify, 404)
	actions := f.batch(t, "upload", f.basic, 200, spec)[0].Actions
	upload := actionAuth(t, actions.Upload, href)
	check := actionAuth(t, actions.Verify, f.base+"verify")
	f.send(t, "PUT", href, upload, "short", 401)
	f.send(t, "PUT", f.base+lfsSpec("other").OID, upload, body, 401)
	f.send(t, "PUT", href, check, body, 401)
	f.send(t, "PUT", href, upload, strings.Repeat("x", len(body)), 422)
	f.send(t, "PUT", href, upload, body, 200)
	f.send(t, "POST", f.base+"verify", check, verify, 200)
	f.send(t, "POST", f.base+"verify", f.basic, fmt.Sprintf(`{"oid":%q,"size":0}`, spec.OID), 422)
	if got := f.batch(t, "upload", f.basic, 200, spec)[0]; got.Actions != nil || got.Error != nil {
		t.Fatal("requested duplicate upload")
	}
	if orphan := f.batch(t, "download", f.basic, 200, spec)[0]; orphan.Actions != nil || orphan.Error == nil || orphan.Error.Code != 404 {
		t.Fatal("issued an action for an orphan")
	}
	f.send(t, "GET", href, f.basic, "", 404)
	tip := f.commitPointer(t, spec)
	result := f.batch(t, "download", f.basic, 200, spec, lfsSpec("absent"))
	if diff := cmp.Diff(&delivery.LFSError{Code: 404, Message: "Object not found."}, result[1].Error); diff != "" {
		t.Fatal(diff)
	}
	get := actionAuth(t, result[0].Actions.Download, href)
	if got := f.send(t, "GET", href, get, "", 200); got != body {
		t.Fatal("unexpected object content")
	}
	f.send(t, "GET", href, upload, "", 401)
	f.send(t, "GET", f.base+lfsSpec("other").OID, get, "", 401)
	f.batch(t, "download", get, 401, spec)
	f.store.revoked.Store(true)
	f.send(t, "GET", href, get, "", 401)
	f.send(t, "POST", f.base+"verify", check, verify, 401)
	f.store.revoked.Store(false)
	if err := f.s.disk.DeleteBranch(t.Context(), f.store.repo, "assets", tip); err != nil {
		t.Fatal(err)
	}
	f.send(t, "GET", href, get, "", 404)
}

func TestLFSPublicDownload(t *testing.T) {
	t.Parallel()
	f := newLFSFixture(t)
	const body = "public"
	spec, orphan := lfsSpec(body), lfsSpec("orphan")
	f.send(t, "PUT", f.base+spec.OID, f.basic, body, 200)
	f.commitPointer(t, spec)
	// Simulate loss after a valid commit, since web edits now reject missing objects.
	if err := os.Remove(filepath.Join(f.root, "lfs", f.store.repo.ID, spec.OID[:2], spec.OID[2:4], spec.OID)); err != nil {
		t.Fatal(err)
	}
	f.store.public.Store(true)
	if got := f.batch(t, "download", "", 200, spec)[0]; got.Error == nil || got.Error.Code != 404 {
		t.Fatal("offered missing object")
	}
	f.batch(t, "upload", "", 401, spec)
	f.send(t, "PUT", f.base+spec.OID, "", body, 401)
	f.send(t, "POST", f.base+"verify", "", fmt.Sprintf(`{"oid":%q,"size":6}`, spec.OID), 401)
	f.send(t, "PUT", f.base+spec.OID, f.basic, body, 200)
	f.send(t, "PUT", f.base+orphan.OID, f.basic, "orphan", 200)
	items := f.batch(t, "download", "", 200, spec, orphan)
	if items[1].Error == nil || items[1].Error.Code != 404 || items[1].Actions != nil {
		t.Fatal("orphan leaked to anonymous reader")
	}
	f.send(t, "GET", f.base+orphan.OID, "", "", 404)
	auth := actionAuth(t, items[0].Actions.Download, f.base+spec.OID)
	for _, token := range []string{"", auth} {
		if got := f.send(t, "GET", f.base+spec.OID, token, "", 200); got != body {
			t.Fatal("incorrect public download")
		}
	}
	f.send(t, "GET", f.base+spec.OID, "Bearer invalid", "", 401)
	f.store.public.Store(false)
	f.send(t, "GET", f.base+spec.OID, auth, "", 401)
}

func TestLFSSSHRevocation(t *testing.T) {
	t.Parallel()
	f := newLFSFixture(t)
	cmd := "git-lfs-authenticate '" + f.path + "' upload"
	spec := lfsSpec("asset")
	action, err := f.s.AuthenticateLFS(t.Context(), cmd, "test-fingerprint", f.host.URL)
	if err != nil {
		t.Fatal(err)
	}
	token := actionAuth(t, action, f.host.URL+f.path+"/info/lfs")
	ticket, err := parseLFSTicket(strings.TrimPrefix(token, "Bearer "))
	if err != nil || time.Until(ticket.ExpiresAt) > 5*time.Minute || time.Until(ticket.ExpiresAt) < 4*time.Minute {
		t.Fatal("incorrect discovery lifetime")
	}
	ticket.ExpiresAt = time.Now().Add(-time.Minute)
	data, err := json.Marshal(ticket)
	if err != nil {
		t.Fatal(err)
	}
	payload := base64.RawURLEncoding.EncodeToString(data)
	expired := "Bearer " + payload + "." + base64.RawURLEncoding.EncodeToString(lfsMAC(payload))
	f.batch(t, "upload", expired, 401, spec)
	f.batch(t, "download", token, 401, spec)
	f.batch(t, "upload", token+"x", 401, spec)
	f.send(t, "POST", strings.Replace(f.base, "/test.git/", "/other.git/", 1)+"batch", token,
		fmt.Sprintf(`{"operation":"upload","objects":[{"oid":%q,"size":5}]}`, spec.OID), 401)
	actions := f.batch(t, "upload", token, 200, spec)[0].Actions
	auth := actionAuth(t, actions.Upload, f.base+spec.OID)
	for _, flag := range []*atomic.Bool{&f.store.revoked, &f.store.readOnly, &f.store.archived, &f.store.replaceCredential, &f.store.replaceUser} {
		flag.Store(true)
		f.batch(t, "upload", token, 401, spec)
		f.send(t, "PUT", f.base+spec.OID, auth, "asset", 401)
		flag.Store(false)
	}
	f.send(t, "PUT", f.base+spec.OID, auth, "asset", 200)
	f.store.revoked.Store(true)
	if _, err := f.s.AuthenticateLFS(t.Context(), cmd, "test-fingerprint", f.host.URL); !errors.Is(err, errDenied) {
		t.Fatal("issued ticket for revoked SSH key")
	}
	f.store.offline.Store(true)
	f.batch(t, "upload", token, 503, spec)
}

func TestLFSProtocolLimits(t *testing.T) {
	t.Parallel()
	f := newLFSFixture(t)
	spec := lfsSpec("abc")
	f.batch(t, "upload", f.basic, 413, make([]delivery.LFSObjectSpec, 1001)...)
	for _, tc := range []struct {
		body string
		code int
	}{
		{`{"operation":"invalid","objects":[]}`, 422},
		{`{"operation":"upload","objects":[],"transfers":["unknown"]}`, 422},
		{`{"operation":"upload","objects":[],"hash_algo":"sha1"}`, 422},
		{`{"operation":"upload","objects":[{"oid":"abc"}]}`, 400},
		{`{"operation":"upload","objects":[]}{}`, 400},
		{strings.Repeat(" ", 513<<10), 413},
	} {
		f.send(t, "POST", f.base+"batch", f.basic, tc.body, tc.code)
	}
	bad := f.batch(t, "upload", f.basic, 200, delivery.LFSObjectSpec{OID: strings.ToUpper(spec.OID)},
		delivery.LFSObjectSpec{OID: spec.OID, Size: -1}, delivery.LFSObjectSpec{OID: spec.OID, Size: 3 << 30})
	for i, code := range []int{422, 422, 413} {
		if bad[i].Error == nil || bad[i].Error.Code != code || bad[i].Actions != nil {
			t.Fatalf("expected object error %d at %d", code, i)
		}
	}
	h := LFSHandler{Server: f.s, BaseURL: f.host.URL, MaxObjectSize: 2}
	f.send(t, "PUT", f.base+lfsSpec("").OID, f.basic, "", 200)
	for _, tc := range []struct {
		size int64
		code int
	}{{-1, 411}, {0, 411}, {3, 413}} {
		req := httptest.NewRequestWithContext(t.Context(), "PUT", f.base+spec.OID, strings.NewReader("abc"))
		req.ContentLength = tc.size
		req.Header.Set("Authorization", f.basic)
		out := httptest.NewRecorder()
		h.ServeHTTP(out, req)
		if out.Code != tc.code {
			t.Fatalf("length %d: got %d", tc.size, out.Code)
		}
	}
}

func TestParseSSHAuthCommand(t *testing.T) {
	t.Parallel()
	path := "/" + id.NewWorkspace().String() + "/a-b.git"
	cmd := "git-lfs-authenticate '" + path + "' download"
	if p, op, ok := ParseSSHAuthCommand(cmd); !ok || p != path || op != "download" {
		t.Fatal("rejected valid command")
	}
	for _, invalid := range []string{
		cmd + "; id", cmd + " extra", cmd + "\n", "x " + cmd, cmd + " && false",
		strings.Replace(cmd, "download", "push", 1), strings.Replace(cmd, "'", "", 1),
		strings.Replace(cmd, "a-b", "../x", 1), strings.Replace(cmd, "a-b", "$(id)", 1),
		strings.Replace(cmd, "a-b", "a..b", 1), strings.Replace(cmd, "a-b", "a.git", 1),
		strings.Replace(cmd, "wks_", "repo_", 1), strings.Replace(cmd, "a-b", "a' --help 'b", 1),
	} {
		if _, _, ok := ParseSSHAuthCommand(invalid); ok {
			t.Errorf("accepted %q", invalid)
		}
	}
}

type changeDuringRead struct {
	io.Reader
	change func()
}

func (r changeDuringRead) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if n > 0 {
		r.change()
	}
	return n, err
}

func TestLFSUploadRechecksBeforePublish(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		change func(*lfsStore)
	}{
		{"revoked", 403, func(s *lfsStore) { s.revoked.Store(true) }},
		{"pull mirror", 409, func(s *lfsStore) { s.mirror.Store(true) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newLFSFixture(t)
			spec := lfsSpec("payload")
			req := httptest.NewRequestWithContext(t.Context(), "PUT", f.base+spec.OID, strings.NewReader("payload"))
			req.Header.Set("Authorization", f.basic)
			req.Body = io.NopCloser(changeDuringRead{req.Body, func() { tc.change(f.store) }})
			rec := httptest.NewRecorder()
			f.s.ServeLFSHTTP(rec, req, f.base)
			found, _, err := f.s.disk.HasLFSObject(t.Context(), f.store.repo, spec.OID)
			if rec.Code != tc.status || err != nil || found {
				t.Fatalf("status=%d published=%t err=%v", rec.Code, found, err)
			}
			if files, err := os.ReadDir(filepath.Join(f.root, "lfs", f.store.repo.ID, ".tmp")); err != nil || len(files) != 0 {
				t.Fatalf("upload temporary files: %v %v", files, err)
			}
		})
	}
}
