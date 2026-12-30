package gitserver

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/delivery/gitlocal"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// RegisterAttachmentControl keeps all file operations on the private Unix socket.
func (s *Server) RegisterAttachmentControl(mux *http.ServeMux) {
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		mux.HandleFunc(method+" /v1/repos/{workspace}/{repo}/attachments/{attachmentId}", s.attachment)
	}
}

func (s *Server) attachment(w http.ResponseWriter, req *http.Request) {
	ws, repo, key := req.PathValue("workspace"), req.PathValue("repo"), req.PathValue("attachmentId")
	if _, err := id.ParseWorkspace(ws); err != nil || !id.ValidRepository(repo) || !id.ValidGitAttachment(key) || req.URL.RawQuery != "" {
		browseError(w, gitexec.ErrInvalidQuery)
		return
	}
	write := req.Method == http.MethodPut || req.Method == http.MethodDelete
	ctx, cancel := context.WithTimeout(req.Context(), 30*time.Minute)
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
	controller := http.NewResponseController(w)
	deadline, _ := ctx.Deadline()
	_ = controller.SetReadDeadline(deadline)
	_ = controller.SetWriteDeadline(deadline)
	defer func() { _ = controller.SetWriteDeadline(time.Time{}); _ = controller.SetReadDeadline(time.Time{}) }()
	r, err := s.store.ByID(ctx, ws, repo)
	if err != nil {
		if app, ok := apperr.As(err); ok && app.Kind == apperr.KindNotFound {
			browseError(w, gitexec.ErrPathNotFound)
		} else {
			browseError(w, err)
		}
		return
	}
	if r.DeletedAt != nil || r.State != "ready" {
		browseError(w, gitexec.ErrPathNotFound)
		return
	}
	if !write {
		file, size, err := s.disk.OpenAttachment(r, key)
		if err != nil {
			browseError(w, err)
			return
		}
		defer func() { _ = file.Close() }()
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Disposition", `attachment; filename="download"`)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		if _, err = io.CopyN(w, file, size); err != nil {
			panic(http.ErrAbortHandler)
		}
		return
	}
	if write && r.RestoreOperationID != "" {
		writeControlError(w, delivery.RepositoryRestoring())
		return
	}
	if r.ArchivedAt != nil {
		controlError(w, http.StatusConflict, "REPOSITORY_ARCHIVED", "Repository is archived.")
		return
	}
	actor := req.Header.Get(gitlocal.ActorHeader)
	if _, err = id.ParseUser(actor); err != nil || len(req.Header.Values(gitlocal.ActorHeader)) != 1 {
		browseError(w, gitexec.ErrInvalidQuery)
		return
	}
	active, err := s.store.IsGitPrincipal(ctx, ws, actor)
	if err != nil {
		browseError(w, err)
		return
	}
	perms, err := delivery.RepositoryPermissions(ctx, s.store, r, actor)
	if err != nil {
		browseError(w, err)
		return
	}
	if !active || !perms[delivery.ActionRead] || !perms[delivery.ActionRelease] {
		controlError(w, http.StatusForbidden, "FORBIDDEN", "Repository action denied.")
		return
	}
	var result delivery.AttachmentDigest
	if req.Method == http.MethodDelete {
		err = s.disk.DeleteAttachment(r, key)
	} else {
		size, e := strconv.ParseInt(req.Header.Get(gitlocal.AttachmentSizeHeader), 10, 64)
		if e != nil {
			browseError(w, gitexec.ErrInvalidQuery)
			return
		}
		result, err = s.disk.PutAttachment(ctx, r, key, delivery.AttachmentDigest{SizeBytes: size, SHA256: req.Header.Get(gitlocal.AttachmentHashHeader)}, req.Body)
	}
	if err != nil {
		writeControlError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(result)
}
