package gitserver

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/crypto/ssh"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/delivery/gitlocal"
	"solomast/internal/platform/id"
)

func TestPushPreflight(t *testing.T) {
	t.Parallel()
	a, b, absent := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("0", 40)
	refs := []delivery.Ref{{Name: "refs/heads/main", OID: a}, {Name: "refs/tags/v1", OID: a}}
	advance := delivery.Change{Ref: "refs/heads/main", Old: a, New: b}
	for _, tc := range []struct {
		name    string
		changes []delivery.Change
		want    bool
	}{
		{"branch and tag", []delivery.Change{advance, {Ref: "refs/tags/v2", Old: absent, New: b}}, true},
		{"stale expectation", []delivery.Change{{Ref: advance.Ref, Old: b, New: a}}, false},
		{"delete default", []delivery.Change{{Ref: advance.Ref, Old: a, New: absent}}, false},
		{"replace tag", []delivery.Change{{Ref: "refs/tags/v1", Old: a, New: b}}, false},
		{"duplicate update", []delivery.Change{advance, advance}, false},
		{"private namespace", []delivery.Change{{Ref: "refs/reviews/hidden", Old: absent, New: a}}, false},
		{"no changes", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := validPush(tc.changes, refs, "main"); got != tc.want {
				t.Fatalf("allowed=%v", got)
			}
		})
	}
}

func TestPushRecovery(t *testing.T) {
	t.Parallel()
	a, b, absent := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("0", 40)
	changes := []delivery.Change{
		{Ref: "refs/heads/main", Old: a, New: b},
		{Ref: "refs/tags/new", Old: absent, New: b},
		{Ref: "refs/heads/old", Old: b, New: absent},
	}
	applied, err := appliedChanges(changes, []delivery.Ref{{Name: changes[0].Ref, OID: b}})
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff([]delivery.Change{changes[0], changes[2]}, applied); diff != "" {
		t.Fatal(diff)
	}
	if _, err := appliedChanges(changes, nil); err == nil {
		t.Fatal("unexplained loss of main must require reconciliation")
	}
}

func TestWriteAdmission(t *testing.T) {
	t.Parallel()
	s := New(nil, nil)
	if !s.enter("a", true) || s.enter("a", true) || !s.enter("b", true) || !s.enter("a", false) {
		t.Fatal("incorrect repository locking")
	}
	s.leave("a", false)
	s.leave("b", true)
	s.leave("a", true)
	if !s.enter("a", true) {
		t.Fatal("released writer still busy")
	}
	s.leave("a", true)
}

func TestRejectUnexpectedTransports(t *testing.T) {
	t.Parallel()
	for _, p := range []string{"/x.git/objects/info/packs", "/x.git/config", "/x.git/info/refs?service=git-upload-pack&extra=1", "/x.git/info/refs?service=git-receive-pack-extra", "/x.git/git-receive-pack"} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, p, nil)
		if _, _, _, ok := parseHTTP(r); ok {
			t.Errorf("unexpected HTTP route %s", p)
		}
	}
	for _, command := range []string{"sh", "git-upload-pack '../repo.git'", "git-receive-pack --help", "git-upload-pack '/wks_00000000000000000000000000/shop.git' extra"} {
		if gitCommand.MatchString(command) {
			t.Errorf("unexpected SSH command %q", command)
		}
	}
}

func TestAllowedObjectIDs(t *testing.T) {
	t.Parallel()
	for _, n := range []int{40, 64} {
		a, b, absent := strings.Repeat("a", n), strings.Repeat("B", n), strings.Repeat("0", n)
		for _, tc := range []struct {
			ref, old, next string
			want           bool
		}{
			{"refs/heads/main", a, b, true},
			{"refs/heads/main", a, absent, false},
			{"refs/heads/topic", b, absent, true},
			{"refs/tags/v1", absent, b, true},
			{"refs/tags/v1", a, b, false},
			{"refs/heads/topic", a, a, false},
			{"refs/heads/topic", "x" + a[1:], b, false},
			{"refs/heads/topic", a, b[1:] + "g", false},
			{"refs/heads/topic", a, strings.Repeat("1", 40+64-n), false},
			{"refs/heads/topic", a[1:], b[1:], false},
		} {
			c := delivery.Change{Ref: tc.ref, Old: tc.old, New: tc.next}
			if got := allowed(c, "main"); got != tc.want {
				t.Errorf("allowed(%+v) = %v, want %v", c, got, tc.want)
			}
		}
	}
}

type drainStore struct {
	Store
	ready, creating           delivery.Repository
	readStarted, writeStarted chan context.Context
	release                   chan struct{}
}

func (d *drainStore) ByName(context.Context, string, string) (delivery.Repository, error) {
	return d.ready, nil
}

func (d *drainStore) Authorize(context.Context, delivery.Repository, string, string, bool) (delivery.AuthorizedCredential, error) {
	return delivery.AuthorizedCredential{ID: id.NewGitCredential(), UserID: id.NewUser().String()}, nil
}

func (d *drainStore) PendingPush(context.Context, delivery.Repository) (delivery.Push, error) {
	return delivery.Push{}, nil
}

func (d *drainStore) ByID(ctx context.Context, _, repo string) (delivery.Repository, error) {
	switch repo {
	case d.creating.ID:
		d.writeStarted <- ctx
		select {
		case <-d.release:
			return d.creating, nil
		case <-ctx.Done():
			return delivery.Repository{}, ctx.Err()
		}
	case d.ready.ID:
		d.readStarted <- ctx
		<-ctx.Done()
		return delivery.Repository{}, ctx.Err()
	default:
		return delivery.Repository{}, delivery.Missing()
	}
}

func TestDrainStopsReadsAndWaitsForWrites(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	root := filepath.Join(t.TempDir(), "root")
	if err := gitexec.Initialize(root); err != nil {
		t.Fatal(err)
	}
	disk, err := gitexec.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	ws := id.NewWorkspace().String()
	d := &drainStore{
		ready:       delivery.Repository{ID: id.NewRepository(), WorkspaceID: ws, State: "provisioning", DefaultBranch: "main", Name: "shop", Visibility: "public"},
		creating:    delivery.Repository{ID: id.NewRepository(), WorkspaceID: ws, State: "provisioning", DefaultBranch: "main"},
		readStarted: make(chan context.Context, 1), writeStarted: make(chan context.Context, 1), release: make(chan struct{}),
	}
	if err := disk.Prepare(ctx, d.ready); err != nil {
		t.Fatal(err)
	}
	d.ready.State = "ready"
	s := New(d, disk)
	s.readGrace = 150 * time.Millisecond
	dir, err := os.MkdirTemp("/tmp", "sm-drain-")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	listen := func(network, addr string) net.Listener {
		t.Helper()
		l, err := (&net.ListenConfig{}).Listen(ctx, network, addr)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = l.Close() })
		return l
	}
	socket := filepath.Join(dir, "control.sock")
	client := gitlocal.New(socket)
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	l := Listeners{Local: listen("unix", socket), HTTP: listen("tcp", "127.0.0.1:0"), SSH: listen("tcp", "127.0.0.1:0"), HostKey: signer}
	serveCtx, drain := context.WithCancel(ctx)
	stopped := make(chan error, 1)
	go func() { stopped <- s.Serve(serveCtx, l) }()
	defer drain()
	release := sync.OnceFunc(func() { close(d.release) })
	defer release()

	// Both native upload-pack processes wait for client input, including a blocked HTTP request body.
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", l.HTTP.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if _, err = fmt.Fprintf(conn, "POST /%s/shop.git/git-upload-pack HTTP/1.1\r\nHost: git\r\nContent-Type: application/x-git-upload-pack-request\r\nContent-Length: 4\r\n\r\n", ws); err != nil {
		t.Fatal(err)
	}
	sshClient, err := ssh.Dial("tcp", l.SSH.Addr().String(), &ssh.ClientConfig{
		User: "git", Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)}, HostKeyCallback: ssh.FixedHostKey(signer.PublicKey()), Timeout: 2 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sshClient.Close() }()
	session, err := sshClient.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = session.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	if err = session.Start("git-upload-pack '/" + ws + "/shop.git'"); err != nil {
		t.Fatal(err)
	}
	// A receive-pack request can be waiting for its first packet when shutdown starts.
	body, packet := io.Pipe()
	defer func() { _ = packet.Close() }()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+l.HTTP.Addr().String()+"/"+ws+"/shop.git/git-receive-pack", body)
	if err != nil {
		t.Fatal(err)
	}
	req.SetBasicAuth("git", "test")
	req.ContentLength = 4
	req.Header.Set("Content-Type", "application/x-git-receive-pack-request")
	push := make(chan error, 1)
	go func() {
		res, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
		if err == nil {
			_ = res.Body.Close()
			if res.StatusCode != http.StatusOK {
				err = fmt.Errorf("receive-pack: %s", res.Status)
			}
		}
		push <- err
	}()
	read, write := make(chan error, 1), make(chan error, 1)
	go func() { _, err := client.Refs(ctx, d.ready); read <- err }()
	go func() { write <- client.Prepare(ctx, d.creating) }()
	waitStart := func(ch <-chan context.Context) context.Context {
		t.Helper()
		select {
		case op := <-ch:
			return op
		case <-ctx.Done():
			t.Fatal("operation not admitted")
			return nil
		}
	}
	readCtx, writeCtx := waitStart(d.readStarted), waitStart(d.writeStarted)
	for client.Status(ctx).ActiveTransfers != 5 {
		select {
		case <-ctx.Done():
			t.Fatal("missing active transfer")
		case <-time.After(5 * time.Millisecond):
		}
	}
	start := time.Now()
	drain()
	select {
	case <-readCtx.Done():
		if time.Since(start) < s.readGrace || !errors.Is(readCtx.Err(), context.Canceled) {
			t.Fatalf("early or unexpected read cancellation: %v", readCtx.Err())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("slow control read survived drain")
	}
	if err := <-read; err == nil {
		t.Fatal("cancelled read succeeded")
	}
	if err := conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(conn); errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal("HTTP client still connected")
	}
	closed := make(chan struct{})
	go func() { _ = sshClient.Wait(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("SSH client still connected")
	}
	if got := client.Status(ctx); got.State != "draining" || writeCtx.Err() != nil {
		t.Fatalf("writer interrupted: %+v, %v", got, writeCtx.Err())
	}
	if _, err := io.WriteString(packet, "0000"); err != nil {
		t.Fatal(err)
	}
	_ = packet.Close()
	if err := <-push; err != nil {
		t.Fatalf("accepted receive-pack: %v", err)
	}
	if err := client.Prepare(ctx, delivery.Repository{WorkspaceID: ws, ID: id.NewRepository()}); err == nil {
		t.Fatal("new write during drain")
	} else if rejected, ok := errors.AsType[*gitlocal.Error](err); !ok || rejected.StatusCode != 503 || rejected.Code != "UNAVAILABLE" {
		t.Fatalf("unexpected drain response: %v", err)
	}
	release()
	if err := <-write; err != nil {
		t.Fatalf("accepted write: %v", err)
	}
	select {
	case err := <-stopped:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("shutdown blocked after write")
	}
}

type lifecycleStore struct {
	*drainStore
	persistErr error
}

func (s *lifecycleStore) ByID(context.Context, string, string) (delivery.Repository, error) {
	return s.ready, nil
}

func (s *lifecycleStore) Grants(context.Context, delivery.Repository, string) ([]delivery.RepositoryGrant, error) {
	return nil, nil
}

func (s *lifecycleStore) SetDefaultBranch(_ context.Context, _ delivery.Repository, _, branch string) error {
	if s.persistErr == nil {
		s.ready.DefaultBranch = branch
	}
	return s.persistErr
}

func TestLifecycleControlAndAdmission(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	root := filepath.Join(t.TempDir(), "root")
	if err := gitexec.Initialize(root); err != nil {
		t.Fatal(err)
	}
	disk, err := gitexec.Open(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	r := delivery.Repository{ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String(), OwnerID: id.NewUser().String(), State: "provisioning", Name: "shop", Visibility: "public", DefaultBranch: "initial", InitReadme: true}
	store := &lifecycleStore{drainStore: &drainStore{ready: r}}
	server := New(store, disk)
	handler := server.ControlHandler()
	request := func(method, op, input string, want int) {
		t.Helper()
		req := httptest.NewRequestWithContext(ctx, method, "/v1/repos/"+r.WorkspaceID+"/"+r.ID+"/"+op, strings.NewReader(input))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: %d %s, want %d", method, op, rec.Code, rec.Body.String(), want)
		}
	}
	for _, body := range []string{`{"path":"unsafe"}`, `{"initReadme":true} {}`, `{"gitignoreTemplate":"bad"}`, strings.Repeat(" ", 4097)} {
		request("POST", "prepare", body, 400)
	}
	request("POST", "prepare", "", 409)
	request("POST", "prepare", `{"initReadme":true}`, 200)
	store.ready.State = "ready"
	store.ready.DefaultBranch = "unborn"
	if err := disk.RestoreHEAD(ctx, store.ready); err != nil {
		t.Fatal(err)
	}
	change := `{"defaultBranch":"initial","ownerId":"` + r.OwnerID + `"}`
	request("POST", "default-branch", strings.Replace(change, r.OwnerID, id.NewUser().String(), 1), 409)
	store.persistErr = errors.New("audit failed")
	request("POST", "default-branch", change, 503)
	head, err := os.ReadFile(filepath.Join(root, "repositories", r.ID+".git", "HEAD"))
	if err != nil || string(head) != "ref: refs/heads/unborn\n" {
		t.Fatalf("failed switch left HEAD at %q: %v", head, err)
	}
	store.persistErr = nil
	if !server.enter(r.ID, true) {
		t.Fatal("writer lease unavailable")
	}
	request("POST", "default-branch", change, 503)
	server.leave(r.ID, true)
	request("POST", "default-branch", change, 200)
	if store.ready.DefaultBranch != "initial" {
		t.Fatal("missing durable branch update")
	}
	clonePath := "/" + r.WorkspaceID + "/shop.git"
	store.ready.ArchivedAt = new(time.Now())
	request("GET", "stats", "", 200)
	request("POST", "default-branch", change, 409)
	if _, err := server.authorize(ctx, clonePath, "", "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := server.authorize(ctx, clonePath, "ssh", "key", true); !errors.Is(err, errDenied) {
		t.Fatal("archived write accepted")
	}
	store.ready.DeletedAt = new(time.Now())
	for _, op := range []string{"refs", "stats"} {
		request("GET", op, "", 404)
	}
	if _, err := server.authorize(ctx, clonePath, "", "", false); !errors.Is(err, errDenied) {
		t.Fatal("deleted public repository readable")
	}
}

func TestPreparedChangeAllowed(t *testing.T) {
	t.Parallel()
	z := strings.Repeat("0", 40)
	a := strings.Repeat("a", 40)
	b := strings.Repeat("b", 40)
	c := strings.Repeat("c", 40)
	approved := []delivery.Change{
		{Old: a, New: b, Ref: "refs/heads/main"},
		{Old: c, New: z, Ref: "refs/heads/topic"},
	}
	cases := []struct {
		name   string
		change delivery.Change
		want   bool
	}{
		{"exact default branch", delivery.Change{Old: a, New: b, Ref: "refs/heads/main"}, true},
		{"mirrored HEAD for default branch", delivery.Change{Old: a, New: b, Ref: "HEAD"}, true},
		{"HEAD with mismatched OID rejected", delivery.Change{Old: a, New: c, Ref: "HEAD"}, false},
		{"HEAD deletion rejected", delivery.Change{Old: a, New: z, Ref: "HEAD"}, false},
		{"packed ref delete companion all-zero", delivery.Change{Old: z, New: z, Ref: "refs/heads/topic"}, true},
		{"all-zero for non-deleted ref rejected", delivery.Change{Old: z, New: z, Ref: "refs/heads/main"}, false},
		{"unapproved branch rejected", delivery.Change{Old: z, New: b, Ref: "refs/heads/other"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := preparedChangeAllowed(approved, "main", tc.change); got != tc.want {
				t.Fatalf("preparedChangeAllowed(%+v) = %v, want %v", tc.change, got, tc.want)
			}
		})
	}
}
