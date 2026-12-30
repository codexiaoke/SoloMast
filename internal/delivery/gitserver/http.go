package gitserver

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"solomast/internal/delivery"
	"solomast/internal/delivery/gitexec"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/crypto"
)

// ServeHTTP routes LFS before Smart HTTP without exposing loose Git objects.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if strings.Contains(r.URL.Path, lfsObjects) {
		if s.lfsBaseURL == "" {
			w.Header().Set("Content-Type", lfsMediaType)
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(delivery.LFSError{Message: "Git LFS is not enabled on this server."})
			return
		}
		LFSHandler{Server: s, BaseURL: s.lfsBaseURL, MaxObjectSize: s.lfsMaxObjectSize}.ServeHTTP(w, r)
		return
	}
	path, service, advertise, ok := parseHTTP(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	write := service == "git-receive-pack"
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
	defer cancel()
	stopRead, running := s.watchRead(cancel, requestConn(r))
	if !running {
		http.Error(w, "Git draining", http.StatusServiceUnavailable)
		return
	}
	defer stopRead()
	var kind, fp string
	if r.Header.Get("Authorization") != "" {
		_, token, valid := r.BasicAuth()
		if valid {
			kind = "token"
			fp = crypto.HashToken(token)
		} else {
			challenge(w)
			return
		}
	}
	ss, err := s.authorize(ctx, path, kind, fp, write)
	if err != nil {
		if app, ok := apperr.As(err); ok && app.Code == "REPOSITORY_PULL_MIRROR_READONLY" {
			http.Error(w, app.Code+" "+app.Message, http.StatusConflict)
			return
		}
		if app, ok := apperr.As(err); errors.Is(err, errDenied) || ok && app.Kind == apperr.KindNotFound {
			challenge(w)
		} else {
			http.Error(w, "Git temporarily unavailable", http.StatusServiceUnavailable)
		}
		return
	}
	writing := write && !advertise
	if writing {
		stopRead()
	}
	if !s.enter(ss.repo.ID, writing) {
		http.Error(w, "Git busy", http.StatusServiceUnavailable)
		return
	}
	defer s.leave(ss.repo.ID, writing)
	v2 := !write && r.Header.Get("Git-Protocol") == "version=2"
	var in io.Reader
	if advertise {
		w.Header().Set("Content-Type", "application/x-"+service+"-advertisement")
		if !v2 {
			prefix := "001e# service=git-upload-pack\n0000"
			if write {
				prefix = "001f# service=git-receive-pack\n0000"
			}
			if _, err = io.WriteString(w, prefix); err != nil {
				return
			}
		}
	} else {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<30)
		in = r.Body
		switch r.Header.Get("Content-Encoding") {
		case "gzip":
			gz, e := gzip.NewReader(in)
			if e != nil {
				w.WriteHeader(400)
				return
			}
			defer func() { _ = gz.Close() }()
			in = io.LimitReader(gz, 1<<30)
		case "", "identity":
		default:
			w.WriteHeader(415)
			return
		}
		w.Header().Set("Content-Type", "application/x-"+service+"-result")
	}
	err = s.transfer(ctx, ss, gitexec.Transfer{Write: write, HTTP: true, Advertise: advertise, V2: v2, In: in, Out: w})
	if err != nil {
		slog.Warn("Git HTTP transfer interrupted", "repository", ss.repo.ID, "write", write)
		// Do not append an HTTP error page to a partially streamed Git packet.
		panic(http.ErrAbortHandler)
	}
}

func challenge(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Basic realm="SoloMast Git"`)
	w.WriteHeader(http.StatusUnauthorized)
}

func parseHTTP(r *http.Request) (string, string, bool, bool) {
	if r.URL.RawPath != "" {
		return "", "", false, false
	}
	for _, service := range []string{"git-upload-pack", "git-receive-pack"} {
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/info/refs") && r.URL.RawQuery == "service="+service {
			return strings.TrimSuffix(r.URL.Path, "/info/refs"), service, true, true
		}
		if r.Method == http.MethodPost && r.URL.RawQuery == "" && strings.HasSuffix(r.URL.Path, "/"+service) && r.Header.Get("Content-Type") == "application/x-"+service+"-request" {
			return strings.TrimSuffix(r.URL.Path, "/"+service), service, false, true
		}
	}
	return "", "", false, false
}
