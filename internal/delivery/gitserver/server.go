// Package gitserver serves Git transports while the panel is offline.
package gitserver

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/delivery/gitlocal"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// Store restricts the hosting process to lookup, authorization and push receipts.
type Store interface {
	ByName(context.Context, string, string) (delivery.Repository, error)
	ByID(context.Context, string, string) (delivery.Repository, error)
	Authorize(context.Context, delivery.Repository, string, string, bool) (delivery.AuthorizedCredential, error)
	BeginPush(context.Context, delivery.Repository, delivery.Push) error
	PendingPush(context.Context, delivery.Repository) (delivery.Push, error)
	FinishPush(context.Context, delivery.Repository, delivery.Push, []delivery.Change) error
}

// Server owns all access to a single storage root.
type Server struct {
	store         Store
	disk          *gitexec.Storage
	mu            sync.Mutex
	writers       map[string]bool
	status        gitlocal.Status
	reads, writes sync.WaitGroup
	readGrace     time.Duration
	readCtx       context.Context
	cancelReads   context.CancelFunc
}

// New constructs a single-instance Git host.
func New(store Store, disk *gitexec.Storage) *Server {
	readCtx, cancel := context.WithCancel(context.Background())
	return &Server{
		store:       store,
		disk:        disk,
		writers:     map[string]bool{},
		status:      gitlocal.Status{State: "running"},
		readGrace:   5 * time.Second,
		readCtx:     readCtx,
		cancelReads: cancel,
	}
}

// Handshakes and authorization are interruptible until a writer takes its lease.
// Stop watching before write admission so that a drain can never cancel an accepted write.
func (s *Server) watchRead(cancel context.CancelFunc, conn net.Conn) (func(), bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.status.State != "running" {
		return nil, false
	}
	s.reads.Add(1)
	stop := context.AfterFunc(s.readCtx, func() {
		cancel()
		// Cancelling Git alone cannot unblock a copy waiting on the client socket.
		if conn != nil {
			_ = conn.Close()
		}
	})
	return sync.OnceFunc(func() {
		stop()
		s.reads.Done()
	}), true
}

func (s *Server) enter(repo string, write bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.status.State != "running" || s.status.ActiveTransfers >= 32 || write && s.writers[repo] {
		return false
	}
	if write {
		s.writers[repo] = true
		s.writes.Add(1)
	}
	s.status.ActiveTransfers++
	return true
}

func (s *Server) leave(repo string, write bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if write {
		delete(s.writers, repo)
		s.writes.Done()
	}
	s.status.ActiveTransfers--
}

func (s *Server) snapshot() gitlocal.Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

func controlError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(gitlocal.Error{Code: code, Message: message})
}

// ControlHandler is mounted exclusively on the protected Unix listener.
func (s *Server) ControlHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/status", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(s.snapshot())
	})
	operation := func(w http.ResponseWriter, req *http.Request) {
		ws, repo := req.PathValue("workspace"), req.PathValue("repo")
		if _, err := id.ParseWorkspace(ws); err != nil || !id.ValidRepository(repo) {
			controlError(w, http.StatusBadRequest, "INVALID_GIT_REQUEST", "Invalid workspace or repository ID.")
			return
		}
		write := req.Method == http.MethodPost
		ctx, cancel := context.WithTimeout(req.Context(), 12*time.Second)
		defer cancel()
		if !write {
			done, ok := s.watchRead(cancel, requestConn(req))
			if !ok {
				controlError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Git hosting is draining.")
				return
			}
			defer done()
		}
		if !s.enter(repo, write) {
			controlError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Git hosting is busy or draining.")
			return
		}
		defer s.leave(repo, write)
		r, err := s.store.ByID(ctx, ws, repo)
		if err != nil {
			if app, ok := apperr.As(err); ok && app.Kind == apperr.KindNotFound {
				controlError(w, http.StatusNotFound, "REPOSITORY_NOT_FOUND", "Repository not found.")
			} else {
				controlError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Repository lookup unavailable.")
			}
			return
		}
		var result any = true
		if write {
			err = s.disk.Prepare(ctx, r)
		} else if r.State == "ready" {
			result, err = s.disk.Refs(ctx, r)
		} else {
			controlError(w, http.StatusConflict, "REPOSITORY_NOT_READY", "Repository is not ready.")
			return
		}
		if err != nil {
			controlError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Git operation unavailable.")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	}
	mux.HandleFunc("POST /v1/repos/{workspace}/{repo}/prepare", operation)
	mux.HandleFunc("GET /v1/repos/{workspace}/{repo}/refs", operation)
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		controlError(w, http.StatusNotFound, "NOT_FOUND", "Unknown control operation.")
	})
	return mux
}

type session struct {
	repo       delivery.Repository
	kind, fp   string
	credential delivery.AuthorizedCredential
}

var errDenied = errors.New("access denied")

func (s *Server) authorize(ctx context.Context, path, kind, fp string, write bool) (session, error) {
	ws, name, ok := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	if _, err := id.ParseWorkspace(ws); err != nil || !ok || !strings.HasSuffix(name, ".git") {
		return session{}, errDenied
	}
	name = strings.TrimSuffix(name, ".git")
	if !delivery.ValidName(name) {
		return session{}, errDenied
	}
	r, err := s.store.ByName(ctx, ws, name)
	if err != nil {
		return session{}, err
	}
	if r.State != "ready" {
		return session{}, errDenied
	}
	ss := session{repo: r, kind: kind, fp: fp}
	if !write && r.Visibility == "public" && kind == "" {
		return ss, nil
	}
	if fp == "" {
		return session{}, errDenied
	}
	ss.credential, err = s.store.Authorize(ctx, r, kind, fp, write)
	if err != nil {
		return session{}, err
	}
	if ss.credential.ID == "" || ss.credential.UserID == "" {
		return session{}, errDenied
	}
	return ss, nil
}

func (s *Server) transfer(ctx context.Context, ss session, t gitexec.Transfer) error {
	if !t.Write || t.Advertise {
		return s.disk.Transfer(ctx, ss.repo, t)
	}
	if err := s.reconcile(ctx, ss.repo); err != nil {
		return fmt.Errorf("recover previous push: %w", err)
	}
	p := delivery.Push{
		ID: id.NewOperation().String(), CredentialID: ss.credential.ID,
		ActorID: ss.credential.UserID, Protocol: ss.kind,
	}
	check := func(prepared bool, changes []delivery.Change) error {
		checkCtx, cancel := context.WithTimeout(ctx, 7*time.Second)
		defer cancel()
		// A credential can be revoked while the client is uploading its pack.
		key, err := s.store.Authorize(checkCtx, ss.repo, ss.kind, ss.fp, true)
		if err != nil || key != ss.credential || len(changes) == 0 {
			return errDenied
		}
		if prepared {
			if len(p.Changes) == 0 {
				return errDenied
			}
			for _, change := range changes {
				if !slices.Contains(p.Changes, change) {
					return errDenied
				}
			}
			return nil
		}
		if p.Changes != nil {
			return errDenied
		}
		// Reject stale client expectations before writing the recovery journal. A failed
		// comparison must never look like a third party modified the repository on disk.
		refs, err := s.disk.Refs(checkCtx, ss.repo)
		if err != nil {
			return err
		}
		if !validPush(changes, refs, ss.repo.DefaultBranch) {
			return errDenied
		}
		p.Changes = changes
		return s.store.BeginPush(checkCtx, ss.repo, p)
	}
	err := gitexec.WithHooks(ctx, check, func(socket string) error { t.HookSocket = socket; return s.disk.Transfer(ctx, ss.repo, t) })
	// Git may have already committed when the client disconnects.
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	if receiptErr := s.reconcile(cleanup, ss.repo); receiptErr != nil {
		slog.Error("Git receipt pending", "repository", ss.repo.ID, "operation", p.ID)
		return receiptErr
	}
	return err
}

func validPush(changes []delivery.Change, refs []delivery.Ref, branch string) bool {
	current := make(map[string]string, len(refs))
	for _, r := range refs {
		current[r.Name] = r.OID
	}
	seen := make(map[string]bool, len(changes))
	for _, c := range changes {
		if seen[c.Ref] || !allowed(c, branch) {
			return false
		}
		seen[c.Ref] = true
		if v := current[c.Ref]; v != c.Old && (v != "" || !zero(c.Old)) {
			return false
		}
	}
	return len(changes) > 0
}

func allowed(c delivery.Change, branch string) bool {
	if len(c.Old) != len(c.New) || len(c.Old) != 40 && len(c.Old) != 64 || strings.EqualFold(c.New, c.Old) {
		return false
	}
	var oid [32]byte
	if _, err := hex.Decode(oid[:], []byte(c.Old)); err != nil {
		return false
	}
	if _, err := hex.Decode(oid[:], []byte(c.New)); err != nil {
		return false
	}
	if strings.HasPrefix(c.Ref, "refs/tags/") {
		return zero(c.Old)
	}
	return strings.HasPrefix(c.Ref, "refs/heads/") && (!zero(c.New) || c.Ref != "refs/heads/"+branch)
}

func zero(oid string) bool { return len(oid) > 0 && strings.Trim(oid, "0") == "" }

func (s *Server) reconcile(ctx context.Context, r delivery.Repository) error {
	p, err := s.store.PendingPush(ctx, r)
	if err != nil || p.ID == "" {
		return err
	}
	refs, err := s.disk.Refs(ctx, r)
	if err != nil {
		return err
	}
	applied, err := appliedChanges(p.Changes, refs)
	if err != nil {
		return err
	}
	return s.store.FinishPush(ctx, r, p, applied)
}

func appliedChanges(changes []delivery.Change, refs []delivery.Ref) ([]delivery.Change, error) {
	live := map[string]string{}
	for _, ref := range refs {
		live[ref.Name] = ref.OID
	}
	applied := []delivery.Change{}
	for _, change := range changes {
		v := live[change.Ref]
		switch {
		case v == change.New || v == "" && zero(change.New):
			applied = append(applied, change)
		case v == change.Old || v == "" && zero(change.Old):
		default:
			return nil, errors.New("unexpected Git ref during recovery")
		}
	}
	return applied, nil
}
