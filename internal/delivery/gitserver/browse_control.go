package gitserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// RegisterBrowseControl adds only read operations to the private control listener.
func (s *Server) RegisterBrowseControl(mux *http.ServeMux) {
	for _, op := range []string{"branches", "tags", "tree", "blob", "commits", "commit", "compare", "search", "blame", "insights", "archive"} {
		mux.HandleFunc("GET /v1/repos/{workspace}/{repo}/"+op, func(w http.ResponseWriter, req *http.Request) {
			s.browseControl(w, req, op)
		})
	}
}

func (s *Server) browseControl(w http.ResponseWriter, req *http.Request, op string) {
	ws, repo := req.PathValue("workspace"), req.PathValue("repo")
	if _, err := id.ParseWorkspace(ws); err != nil || !id.ValidRepository(repo) || len(req.URL.RawQuery) > 32<<10 {
		browseError(w, gitexec.ErrInvalidQuery)
		return
	}
	q, err := url.ParseQuery(req.URL.RawQuery)
	if err != nil {
		browseError(w, gitexec.ErrInvalidQuery)
		return
	}
	for _, v := range q {
		if len(v) != 1 {
			browseError(w, gitexec.ErrInvalidQuery)
			return
		}
	}
	timeout := 12 * time.Second
	if op == "archive" {
		timeout = 30 * time.Minute
	}
	ctx, cancel := context.WithTimeout(req.Context(), timeout)
	defer cancel()
	done, ok := s.watchRead(cancel, requestConn(req))
	if !ok {
		controlError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Git hosting is busy or draining.")
		return
	}
	defer done()
	if !s.enter(repo, false) {
		controlError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Git hosting is busy or draining.")
		return
	}
	defer s.leave(repo, false)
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
	if r.State != "ready" {
		controlError(w, http.StatusConflict, "REPOSITORY_NOT_READY", "Repository is not ready.")
		return
	}
	// A stalled client must not hold a read slot indefinitely after Git exits.
	controller := http.NewResponseController(w)
	_ = controller.SetWriteDeadline(time.Now().Add(timeout))
	defer func() { _ = controller.SetWriteDeadline(time.Time{}) }()
	if op == "archive" {
		s.serveArchive(ctx, w, r, q)
		return
	}
	result, err := s.browseJSON(ctx, r, op, q)
	if err != nil {
		browseError(w, err)
		return
	}
	// Stay within the client's JSON budget even when escaping expands text.
	var data bytes.Buffer
	enc := json.NewEncoder(&data)
	enc.SetEscapeHTML(false)
	if err = enc.Encode(result); err != nil {
		browseError(w, err)
		return
	}
	if data.Len() > 8<<20 {
		browseError(w, gitexec.ErrFileTooLarge)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(data.Bytes())
}

func (s *Server) browseJSON(ctx context.Context, r delivery.Repository, op string, q url.Values) (any, error) {
	ref, p := q.Get("ref"), q.Get("path")
	var limit int
	if q.Has("limit") {
		n, err := strconv.Atoi(q.Get("limit"))
		if err != nil || n <= 0 {
			return nil, gitexec.ErrInvalidQuery
		}
		limit = n
	}
	switch op {
	case "branches":
		return s.disk.Branches(ctx, r)
	case "tags":
		return s.disk.Tags(ctx, r)
	case "tree":
		return s.disk.Tree(ctx, r, ref, p)
	case "blob":
		var maxBytes int64
		if q.Has("maxBytes") {
			n, err := strconv.ParseInt(q.Get("maxBytes"), 10, 64)
			if err != nil || n <= 0 {
				return nil, gitexec.ErrInvalidQuery
			}
			maxBytes = n
		}
		return s.disk.Blob(ctx, r, ref, p, maxBytes)
	case "commits":
		return s.disk.Commits(ctx, r, ref, delivery.CommitLogOptions{Path: p, Author: q.Get("author"), Cursor: q.Get("cursor"), Limit: limit})
	case "commit":
		return s.disk.CommitDetail(ctx, r, ref)
	case "compare":
		mode := q.Get("mode")
		if mode != "" && mode != "two-dot" && mode != "three-dot" {
			return nil, gitexec.ErrInvalidQuery
		}
		return s.disk.Compare(ctx, r, delivery.CompareOptions{Base: q.Get("base"), Head: q.Get("head"), ThreeDot: mode == "three-dot", Path: p})
	case "search":
		var ignoreCase bool
		if q.Has("ignoreCase") {
			v, err := strconv.ParseBool(q.Get("ignoreCase"))
			if err != nil {
				return nil, gitexec.ErrInvalidQuery
			}
			ignoreCase = v
		}
		return s.disk.Search(ctx, r, ref, delivery.SearchOptions{Query: q.Get("q"), PathPrefix: p, IgnoreCase: ignoreCase, Limit: limit})
	case "blame":
		return s.disk.Blame(ctx, r, ref, p)
	case "insights":
		return s.disk.Insights(ctx, r, ref)
	default:
		return nil, gitexec.ErrInvalidQuery
	}
}

type archiveWriter struct {
	w       http.ResponseWriter
	started bool
}

func (a *archiveWriter) Write(p []byte) (int, error) {
	a.started = true
	return a.w.Write(p)
}

func (s *Server) serveArchive(ctx context.Context, w http.ResponseWriter, r delivery.Repository, q url.Values) {
	format := delivery.ArchiveFormat(q.Get("format"))
	switch format {
	case delivery.ArchiveZIP:
		w.Header().Set("Content-Type", "application/zip")
	case delivery.ArchiveTarGz:
		w.Header().Set("Content-Type", "application/gzip")
	default:
		browseError(w, gitexec.ErrInvalidQuery)
		return
	}
	stream := &archiveWriter{w: w}
	if err := s.disk.Archive(ctx, r, q.Get("ref"), format, stream); err != nil {
		if stream.started {
			// Abort chunked transfer so a partial archive cannot appear successful.
			panic(http.ErrAbortHandler)
		}
		browseError(w, err)
	}
}

func browseError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, gitexec.ErrEmptyRepository):
		controlError(w, http.StatusNotFound, "EMPTY_REPOSITORY", "Repository is empty.")
	case errors.Is(err, gitexec.ErrRefNotFound):
		controlError(w, http.StatusNotFound, "REF_NOT_FOUND", "Revision not found.")
	case errors.Is(err, gitexec.ErrPathNotFound):
		controlError(w, http.StatusNotFound, "PATH_NOT_FOUND", "Path not found.")
	case errors.Is(err, gitexec.ErrNotAFile):
		controlError(w, http.StatusBadRequest, "NOT_A_FILE", "A readable file is required.")
	case errors.Is(err, gitexec.ErrNotADirectory):
		controlError(w, http.StatusBadRequest, "NOT_A_DIRECTORY", "A directory is required.")
	case errors.Is(err, gitexec.ErrInvalidQuery):
		controlError(w, http.StatusBadRequest, "INVALID_GIT_REQUEST", "Invalid Git request.")
	case errors.Is(err, gitexec.ErrFileTooLarge):
		controlError(w, http.StatusRequestEntityTooLarge, "FILE_TOO_LARGE", "Git data exceeds the read limit.")
	case errors.Is(err, gitexec.ErrNoMergeBase):
		controlError(w, http.StatusConflict, "NO_MERGE_BASE", "The revisions have no common ancestor.")
	default:
		controlError(w, http.StatusServiceUnavailable, "UNAVAILABLE", "Git operation unavailable.")
	}
}
