// Package gitserver serves Git transports while the panel is offline.
package gitserver

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path"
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

// Store restricts hosting to lookups, default-branch changes, authorization and write receipts.
type Store interface {
	delivery.GrantReader
	CountPendingPushes(context.Context) (int64, error)
	BackupMetadata(context.Context, delivery.Repository) (json.RawMessage, error)
	HasPullMirror(context.Context, delivery.Repository) (bool, error)
	ActiveMirror(context.Context, delivery.MirrorTask) (delivery.RepositoryMirror, error)
	IsGitPrincipal(context.Context, string, string) (bool, error)
	RecordPRMergeCandidate(context.Context, delivery.Repository, string, delivery.MergeRequest, delivery.MergeResult) error
	ProtectionRules(context.Context, delivery.Repository) ([]delivery.ProtectionRule, error)
	ByName(context.Context, string, string) (delivery.Repository, error)
	ByID(context.Context, string, string) (delivery.Repository, error)
	Authorize(context.Context, delivery.Repository, string, string, bool) (delivery.AuthorizedCredential, error)
	SetDefaultBranch(context.Context, delivery.Repository, string, string) error
	BeginPush(context.Context, delivery.Repository, delivery.Push) error
	PendingPush(context.Context, delivery.Repository) (delivery.Push, error)
	FinishPush(context.Context, delivery.Repository, delivery.Push, []delivery.Change) error
}

// Server owns all access to a single storage root.
type Server struct {
	store            Store
	disk             *gitexec.Storage
	mu               sync.Mutex
	writers          map[string]bool
	readers          map[string]int
	restoring        map[string]bool
	stableReads      map[string]int
	lfsBaseURL       string
	lfsMaxObjectSize int64
	storageRoot      *os.Root
	policy           delivery.OutboundPolicy
	stages           map[string]activeStage
	status           gitlocal.Status
	reads, writes    sync.WaitGroup
	readGrace        time.Duration
	readCtx          context.Context
	cancelReads      context.CancelFunc
}

// New constructs a single-instance Git host.
func New(store Store, disk *gitexec.Storage) *Server {
	return NewWithOutboundPolicy(store, disk, delivery.OutboundPolicy{})
}

// NewWithOutboundPolicy keeps administrator exceptions out of caller-controlled requests.
func NewWithOutboundPolicy(store Store, disk *gitexec.Storage, policy delivery.OutboundPolicy) *Server {
	readCtx, cancel := context.WithCancel(context.Background())
	return &Server{
		store:       store,
		policy:      policy,
		stages:      make(map[string]activeStage),
		disk:        disk,
		writers:     map[string]bool{},
		readers:     map[string]int{},
		restoring:   map[string]bool{},
		stableReads: map[string]int{},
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
	return s.enterRepos([]string{repo}, write)
}

func (s *Server) enterRepos(repos []string, write bool) bool {
	// Opposite-direction operations must use the same stable order. Reserve
	// every writer slot together so a busy peer never leaves a partial lease.
	slices.Sort(repos)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.status.State != "running" || s.status.ActiveTransfers >= 32 {
		return false
	}
	if write {
		for _, repo := range repos {
			if s.writers[repo] || s.stableReads[repo] > 0 {
				return false
			}
		}
		for _, repo := range repos {
			s.writers[repo] = true
		}
		s.writes.Add(1)
	} else {
		for _, repo := range repos {
			if s.restoring[repo] {
				return false
			}
		}
		for _, repo := range repos {
			s.readers[repo]++
		}
	}
	s.status.ActiveTransfers++
	return true
}

func (s *Server) leave(repo string, write bool) {
	s.leaveRepos([]string{repo}, write)
}

func (s *Server) leaveRepos(repos []string, write bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if write {
		for _, repo := range slices.Backward(repos) {
			delete(s.writers, repo)
			delete(s.restoring, repo)
		}
		s.writes.Done()
	} else {
		for _, repo := range repos {
			s.readers[repo]--
			if s.readers[repo] == 0 {
				delete(s.readers, repo)
			}
		}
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
		if r.DeletedAt != nil {
			controlError(w, http.StatusNotFound, "REPOSITORY_NOT_FOUND", "Repository not found.")
			return
		}
		if write && r.ArchivedAt != nil {
			controlError(w, http.StatusConflict, "REPOSITORY_ARCHIVED", "Repository is archived.")
			return
		}
		op := path.Base(req.URL.Path)
		if op != "prepare" && r.State != "ready" {
			controlError(w, http.StatusConflict, "REPOSITORY_NOT_READY", "Repository is not ready.")
			return
		}
		var result any = true
		switch op {
		case "prepare":
			if reservations, ok := s.store.(restoreReservations); ok && r.State == "provisioning" {
				reserved, e := reservations.IsRestoreTarget(ctx, r)
				if e != nil || reserved {
					controlError(w, 409, "REPOSITORY_NOT_READY", "Repository is reserved.")
					return
				}
			}
			if r.ForkParentRepositoryID != nil {
				controlError(w, http.StatusConflict, "REPOSITORY_NOT_READY", "Repository is reserved for a fork.")
				return
			}
			if imports, ok := s.store.(importStore); ok && r.State == "provisioning" {
				op, _, _, e := imports.ImportForRepository(ctx, r)
				if e != nil || op != "" {
					controlError(w, http.StatusConflict, "REPOSITORY_NOT_READY", "Repository is reserved.")
					return
				}
			}
			var templates delivery.Templates
			if !decodeControl(w, req, &templates, true) || !templates.Valid() {
				controlError(w, http.StatusBadRequest, "INVALID_GIT_REQUEST", "Invalid initialization options.")
				return
			}
			if templates != r.Templates() {
				controlError(w, http.StatusConflict, "REPOSITORY_CHANGED", "Initialization options differ.")
				return
			}
			err = s.disk.Prepare(ctx, r)
		case "default-branch":
			var input gitlocal.BranchRequest
			if !decodeControl(w, req, &input, false) || !delivery.ValidBranch(input.DefaultBranch) {
				controlError(w, http.StatusBadRequest, "INVALID_GIT_REQUEST", "Invalid default branch.")
				return
			}
			// The private v1 field carries the requesting principal. Recheck delegated
			// administrators after acquiring the writer lease, before moving HEAD.
			actor := input.OwnerID
			perms, lookupErr := delivery.RepositoryPermissions(ctx, s.store, r, actor)
			if lookupErr != nil {
				controlError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Cannot verify repository access.")
				return
			}
			if !perms[delivery.ActionAdmin] || !perms[delivery.ActionRead] || !input.UpdatedAt.Equal(r.UpdatedAt) || input.PolicyVersion != r.PolicyVersion {
				controlError(w, http.StatusConflict, "REPOSITORY_CHANGED", "Repository changed.")
				return
			}
			err = s.changeDefaultBranch(ctx, r, actor, input.DefaultBranch)
		case "refs", "merge-refs":
			result, err = s.disk.Refs(ctx, r)
		case "stats":
			result, err = s.disk.StorageStats(ctx, r)
		}
		if errors.Is(err, gitexec.ErrBranchMissing) {
			controlError(w, http.StatusConflict, "GIT_BRANCH_NOT_FOUND", "Branch does not exist.")
			return
		}
		if app, ok := apperr.As(err); ok && app.Kind == apperr.KindForbidden {
			controlError(w, http.StatusForbidden, "FORBIDDEN", "Repository action denied.")
			return
		}
		if app, ok := apperr.As(err); ok && app.Kind == apperr.KindConflict {
			controlError(w, http.StatusConflict, app.Code, app.Message)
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
	mux.HandleFunc("POST /v1/repos/{workspace}/{repo}/default-branch", operation)
	mux.HandleFunc("GET /v1/repos/{workspace}/{repo}/stats", operation)
	mux.HandleFunc("GET /v1/repos/{workspace}/{repo}/refs", operation)
	// Ordinary reads may race a writer. A recovery snapshot must exclude one.
	mux.HandleFunc("POST /v1/repos/{workspace}/{repo}/merge-refs", operation)
	s.RegisterBrowseControl(mux)
	s.RegisterImportControl(mux)
	s.registerMirrorControl(mux)
	s.registerBackupControl(mux)
	s.RegisterWriteControl(mux)
	s.RegisterAttachmentControl(mux)
	s.RegisterForkControl(mux)
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		controlError(w, http.StatusNotFound, "NOT_FOUND", "Unknown control operation.")
	})
	return mux
}

func decodeControl(w http.ResponseWriter, req *http.Request, input any, optional bool) bool {
	// A stalled request body must not hold the writer lease through shutdown.
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(5 * time.Second))
	decoder := json.NewDecoder(http.MaxBytesReader(w, req.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(input); err != nil {
		return optional && errors.Is(err, io.EOF)
	}
	return errors.Is(decoder.Decode(new(any)), io.EOF)
}

func (s *Server) changeDefaultBranch(ctx context.Context, r delivery.Repository, actor, branch string) error {
	if err := s.reconcile(ctx, r); err != nil {
		return err
	}
	// A disconnect during symbolic-ref must not cancel the audit or rollback.
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := s.disk.SetDefaultBranch(finish, r, branch); err != nil {
		return err
	}
	if err := s.store.SetDefaultBranch(finish, r, actor, branch); err != nil {
		// A lost commit acknowledgement is ambiguous. Give recovery its own deadline
		// so even a database timeout can be reconciled against the durable value.
		recoverCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer stop()
		current, lookupErr := s.store.ByID(recoverCtx, r.WorkspaceID, r.ID)
		if lookupErr != nil {
			return lookupErr
		}
		if current.DefaultBranch != branch {
			if rollbackErr := s.disk.RestoreHEAD(recoverCtx, current); rollbackErr != nil {
				return rollbackErr
			}
		}
		return err
	}
	return nil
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
	if r.State != "ready" || r.DeletedAt != nil || write && r.ArchivedAt != nil {
		return session{}, errDenied
	}
	if write && r.RestoreOperationID != "" {
		return session{}, delivery.RepositoryRestoring()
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
	check := func(prepared bool, changes []delivery.Change, quarantine string) error {
		checkCtx, cancel := context.WithTimeout(ctx, 7*time.Second)
		defer cancel()
		// Credentials, the active path and write policy can change during upload or before commit.
		key, err := s.store.Authorize(checkCtx, ss.repo, ss.kind, ss.fp, true)
		if err != nil || key != ss.credential || len(changes) == 0 {
			return errDenied
		}
		// Rules can tighten between pre-receive and reference-transaction prepared.
		rules, err := s.store.ProtectionRules(checkCtx, ss.repo)
		if err != nil {
			return err
		}
		for _, change := range changes {
			if strings.HasPrefix(change.Ref, "refs/heads/") {
				decision := delivery.EvaluateDirectRefChange(rules, delivery.DirectRefChangeInput{
					Branch: change.Ref, DefaultBranch: ss.repo.DefaultBranch, UserID: key.UserID, Delete: zero(change.New),
				})
				if !decision.Allowed {
					return errDenied
				}
			}
		}
		if prepared {
			if len(p.Changes) == 0 {
				return errDenied
			}
			for _, change := range changes {
				if !preparedChangeAllowed(p.Changes, ss.repo.DefaultBranch, change) {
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
		if err = s.disk.CheckPushLFS(checkCtx, ss.repo, changes, quarantine); err != nil {
			return err
		}
		p.Changes = changes
		return s.store.BeginPush(checkCtx, ss.repo, p)
	}
	err := gitexec.WithHooks(ctx, check, func(socket string) error { t.HookSocket = socket; return s.disk.Transfer(ctx, ss.repo, t) })
	// Git may have already committed when the client disconnects.
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	if receiptErr := s.reconcilePush(cleanup, ss.repo); receiptErr != nil {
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

// Git's files backend can emit two benign reference-transaction entries that
// pre-receive does not list verbatim: a mirrored HEAD update matching the
// approved default-branch change (Git <= 2.47), and an all-zero loose-ref
// delete paired with an approved packed-ref deletion.
func preparedChangeAllowed(approved []delivery.Change, defaultBranch string, change delivery.Change) bool {
	if slices.Contains(approved, change) {
		return true
	}
	if change.Ref == "HEAD" && !zero(change.New) {
		return slices.Contains(approved, delivery.Change{
			Old: change.Old,
			New: change.New,
			Ref: "refs/heads/" + defaultBranch,
		})
	}
	if zero(change.Old) && zero(change.New) {
		for _, item := range approved {
			if item.Ref == change.Ref && zero(item.New) {
				return true
			}
		}
	}
	return false
}

func (s *Server) reconcile(ctx context.Context, r delivery.Repository) error {
	if r.RestoreOperationID != "" {
		return delivery.RepositoryRestoring()
	}
	// Recheck after host admission because the panel may have enabled replication during upload.
	locked, err := s.store.HasPullMirror(ctx, r)
	if err != nil {
		return err
	}
	if locked {
		return delivery.PullMirrorReadOnly()
	}
	return s.reconcilePush(ctx, r)
}

func (s *Server) reconcilePush(ctx context.Context, r delivery.Repository) error {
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
