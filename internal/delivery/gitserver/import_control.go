package gitserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path"
	"time"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitlocal"
	"solomast/internal/platform/id"
)

type importStore interface {
	ImportForRepository(context.Context, delivery.Repository) (string, string, *delivery.ImportVerification, error)
}

type activeStage struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// RegisterImportControl exposes no caller-controlled policy, filesystem path or Git options.
func (s *Server) RegisterImportControl(mux *http.ServeMux) {
	for _, route := range []string{"/v1/imports/probe", "/v1/imports/cleanup", "/v1/repos/{workspace}/{repo}/imports/stage", "/v1/repos/{workspace}/{repo}/imports/publish"} {
		mux.HandleFunc("POST "+route, s.importControl)
	}
}

func (s *Server) importControl(w http.ResponseWriter, req *http.Request) {
	action := path.Base(req.URL.Path)
	ws, repo := req.PathValue("workspace"), req.PathValue("repo")
	invalid := func() { controlError(w, 400, "INVALID_GIT_REQUEST", "Invalid import request.") }
	if repo != "" {
		if _, err := id.ParseWorkspace(ws); err != nil || !id.ValidRepository(repo) {
			invalid()
			return
		}
	}
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(10 * time.Second))
	var in gitlocal.ImportRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, req.Body, 32<<20))
	dec.DisallowUnknownFields()
	if dec.Decode(&in) != nil || !errors.Is(dec.Decode(new(any)), io.EOF) {
		invalid()
		return
	}
	defer clear(in.PrivateKey)
	_ = rc.SetReadDeadline(time.Time{})
	op := in.OperationID
	if _, err := id.ParseOperation(op); action != "probe" && err != nil {
		invalid()
		return
	}
	var loc delivery.RemoteLocator
	if action == "probe" || action == "stage" {
		var err error
		loc, err = delivery.ParseRemoteLocator(in.SourceURL)
		if err != nil || action == "stage" && (in.Selection == nil || in.Selection.Snapshot == nil) {
			invalid()
			return
		}
	}
	timeout := 30 * time.Second
	if action == "probe" {
		timeout = time.Minute
	}
	if action == "stage" {
		timeout = 30 * time.Minute
	}
	ctx, cancel := context.WithTimeout(req.Context(), timeout)
	defer cancel()
	busy := func() { controlError(w, 503, "UNAVAILABLE", "Git hosting is busy or draining.") }
	if action == "probe" {
		done, ok := s.watchRead(cancel, requestConn(req))
		if !ok {
			busy()
			return
		}
		defer done()
	}
	lease := repo
	if action == "cleanup" {
		lease = op
	}
	write := action != "probe"
	if !s.enter(lease, write) {
		busy()
		return
	}
	defer s.leave(lease, write)
	var result any = true
	var err error
	switch action {
	case "probe":
		result, err = s.disk.ProbeRemote(ctx, loc, in.Auth(), s.policy)
	case "cleanup":
		err = s.cleanupStage(ctx, op)
	default:
		if action == "stage" {
			// Register before checking persisted state so cancellation either interrupts
			// this fetch or wins the database check before any directory is created.
			s.mu.Lock()
			if _, active := s.stages[op]; active {
				s.mu.Unlock()
				busy()
				return
			}
			stage := activeStage{cancel: cancel, done: make(chan struct{})}
			s.stages[op] = stage
			s.mu.Unlock()
			defer func() { s.mu.Lock(); delete(s.stages, op); close(stage.done); s.mu.Unlock() }()
		}
		r, lookupErr := s.store.ByID(ctx, ws, repo)
		imports, ok := s.store.(importStore)
		if lookupErr != nil || !ok {
			busy()
			return
		}
		current, status, verified, e := imports.ImportForRepository(ctx, r)
		if e != nil {
			busy()
			return
		}
		if r.State != "provisioning" || r.Visibility != "private" || r.ArchivedAt != nil || r.DeletedAt != nil ||
			current != op || status != "running" || (action == "publish") != (verified != nil) {
			controlError(w, 409, "IMPORT_CHANGED", "Import reservation changed.")
			return
		}
		if action == "stage" {
			result, err = s.disk.StageImport(ctx, op, r, loc, *in.Selection, in.Auth(), s.policy)
		} else {
			err = s.publishImport(ctx, op, r, verified)
		}
	}
	if err != nil {
		controlError(w, 409, "GIT_IMPORT_FAILED", "Git import operation failed.")
		return
	}
	_ = rc.SetWriteDeadline(time.Now().Add(15 * time.Second))
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}

func (s *Server) cleanupStage(ctx context.Context, op string) error {
	s.mu.Lock()
	stage, ok := s.stages[op]
	s.mu.Unlock()
	if ok {
		stage.cancel()
		select {
		case <-stage.done:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return s.disk.CleanupStaging(op)
}

func (s *Server) publishImport(ctx context.Context, op string, r delivery.Repository, verified *delivery.ImportVerification) error {
	if verified.OperationID != op || !verified.FsckPassed || !verified.ReadyToPublish {
		return errors.New("unverified Git import")
	}
	err := s.disk.PublishStagedImport(ctx, op, r)
	if err == nil {
		return nil
	}
	// A lost acknowledgement after rename can be recovered only for this reserved
	// repository identity and the exact tips recorded before entering publication.
	refs, readErr := s.disk.Refs(ctx, r)
	if readErr != nil || len(refs) != len(verified.ImportedBranches)+len(verified.ImportedTags) {
		return err
	}
	live := make(map[string]string, len(refs))
	for _, ref := range refs {
		live[ref.Name] = ref.OID
	}
	for _, group := range [][]delivery.RemoteRef{verified.ImportedBranches, verified.ImportedTags} {
		for _, ref := range group {
			if live[ref.Name] != ref.OID {
				return err
			}
		}
	}
	return nil
}
