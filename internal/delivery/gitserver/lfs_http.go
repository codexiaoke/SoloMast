package gitserver

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"solomast/internal/delivery"
	"solomast/internal/platform/apperr"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
)

const (
	lfsMediaType = "application/vnd.git-lfs+json"
	lfsTTL       = 5 * time.Minute
	lfsObjects   = "/info/lfs/objects/"
)

var (
	// A host restart invalidates outstanding tickets without persisting a shared secret.
	lfsSigningKey = rand.Text() + rand.Text()
	lfsCommand    = regexp.MustCompile(`^git-lfs-authenticate ('?)(/?wks_[a-z0-9]{26}/[a-z0-9._-]{1,63}\.git)('?) (upload|download)$`)
)

// ParseSSHAuthCommand accepts only a single repository argument and a fixed operation.
func ParseSSHAuthCommand(cmd string) (path, operation string, ok bool) {
	m := lfsCommand.FindStringSubmatch(cmd)
	if m == nil || m[1] != m[3] {
		return "", "", false
	}
	ws, name, _ := strings.Cut(strings.TrimPrefix(m[2], "/"), "/")
	if _, err := id.ParseWorkspace(ws); err != nil || !delivery.ValidName(strings.TrimSuffix(name, ".git")) {
		return "", "", false
	}
	return "/" + ws + "/" + name, m[4], true
}

func validLFSBase(base string) bool {
	u, err := url.Parse(base)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")
}

// AuthenticateLFS exchanges a verified SSH fingerprint for repository-scoped discovery.
func (s *Server) AuthenticateLFS(ctx context.Context, command, fingerprint, baseURL string) (*delivery.LFSAction, error) {
	path, op, ok := ParseSSHAuthCommand(command)
	if !ok || !validLFSBase(baseURL) || s.snapshot().State != "running" {
		return nil, errDenied
	}
	ss, err := s.authorize(ctx, path, "ssh", fingerprint, op == "upload")
	if err != nil {
		return nil, err
	}
	return ss.lfsAction(strings.TrimRight(baseURL, "/")+path+"/info/lfs", op, "", delivery.LFSObjectSpec{}), nil
}

// The credential fingerprint lets the existing authorizer resolve revocation
// without ever putting the original HTTP token into a transfer response.
type lfsTicket struct {
	delivery.LFSAuthTokenClaims
	Kind, Fingerprint string
	Action, OID       string
	Size              int64
}

func lfsMAC(payload string) []byte {
	mac := hmac.New(sha256.New, []byte(lfsSigningKey))
	_, _ = io.WriteString(mac, payload)
	return mac.Sum(nil)
}

func (ss session) lfsAction(href, op, action string, spec delivery.LFSObjectSpec) *delivery.LFSAction {
	ticket := lfsTicket{
		LFSAuthTokenClaims: delivery.LFSAuthTokenClaims{
			WorkspaceID: ss.repo.WorkspaceID, RepositoryID: ss.repo.ID, Operation: op,
			UserID: ss.credential.UserID, CredentialID: ss.credential.ID, ExpiresAt: time.Now().UTC().Add(lfsTTL),
		},
		Kind: ss.kind, Fingerprint: ss.fp, Action: action, OID: spec.OID, Size: spec.Size,
	}
	data, _ := json.Marshal(ticket)
	enc := base64.RawURLEncoding
	payload := enc.EncodeToString(data)
	token := payload + "." + enc.EncodeToString(lfsMAC(payload))
	return &delivery.LFSAction{Href: href, Header: map[string]string{"Authorization": "Bearer " + token}, ExpiresIn: int(lfsTTL.Seconds())}
}

func parseLFSTicket(token string) (lfsTicket, error) {
	var t lfsTicket
	payload, sig, ok := strings.Cut(token, ".")
	if !ok || len(token) > 4096 {
		return t, errDenied
	}
	enc := base64.RawURLEncoding.Strict()
	mac, err := enc.DecodeString(sig)
	if err != nil || !hmac.Equal(mac, lfsMAC(payload)) {
		return t, errDenied
	}
	data, err := enc.DecodeString(payload)
	if err != nil || json.Unmarshal(data, &t) != nil || !time.Now().Before(t.ExpiresAt) {
		return t, errDenied
	}
	return t, nil
}

type lfsRequest struct {
	path, operation, action string
	spec                    delivery.LFSObjectSpec
	batch                   delivery.LFSBatchRequest
}

func (s *Server) authorizeLFS(ctx context.Context, r *http.Request, req lfsRequest) (session, error) {
	write := req.operation == "upload"
	switch len(r.Header.Values("Authorization")) {
	case 0:
		return s.authorize(ctx, req.path, "", "", write)
	case 1:
		if _, token, ok := r.BasicAuth(); ok && token != "" {
			return s.authorize(ctx, req.path, "token", crypto.HashToken(token), write)
		}
	default:
		return session{}, errDenied
	}
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return session{}, errDenied
	}
	t, err := parseLFSTicket(token)
	if err != nil || t.Operation != req.operation {
		return session{}, errDenied
	}
	// Discovery permits a batch. Its child tickets cannot mint further tickets
	// or authorize a different object, endpoint or upload length.
	if t.Action != "" && (t.Action != req.action || t.OID != req.spec.OID || write && t.Size != req.spec.Size) {
		return session{}, errDenied
	}
	// A valid MAC cannot replace the current membership, visibility and credential checks.
	ss, err := s.authorize(ctx, req.path, t.Kind, t.Fingerprint, write)
	if err != nil {
		return session{}, err
	}
	if ss.repo.WorkspaceID != t.WorkspaceID || ss.repo.ID != t.RepositoryID ||
		ss.credential.ID != t.CredentialID || ss.credential.UserID != t.UserID {
		return session{}, errDenied
	}
	return ss, nil
}

// LFSHandler uses an operator-configured public base URL, never the untrusted Host header.
type LFSHandler struct {
	Server        *Server
	BaseURL       string
	MaxObjectSize int64
}

// ServeLFSHTTP exposes LFS independently of the Smart HTTP router.
func (s *Server) ServeLFSHTTP(w http.ResponseWriter, r *http.Request, baseURL string) {
	LFSHandler{Server: s, BaseURL: baseURL}.ServeHTTP(w, r)
}

// ServeHTTP shares admission and shutdown accounting with Git transfers.
func (h LFSHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", lfsMediaType)
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Minute)
	defer cancel()
	s := h.Server
	stop, ok := s.watchRead(cancel, requestConn(r))
	if !ok {
		lfsError(w, http.StatusServiceUnavailable)
		return
	}
	defer stop()
	req, status := parseLFSRequest(w, r)
	if status != 0 {
		lfsError(w, status)
		return
	}
	ss, err := s.authorizeLFS(ctx, r, req)
	if err != nil {
		if app, ok := apperr.As(err); ok && app.Kind == apperr.KindConflict {
			lfsError(w, http.StatusConflict)
		} else if errors.Is(err, errDenied) || ok && app.Kind == apperr.KindNotFound {
			w.Header().Set("LFS-Authenticate", `Basic realm="SoloMast Git"`)
			lfsError(w, http.StatusUnauthorized)
		} else {
			lfsError(w, http.StatusServiceUnavailable)
		}
		return
	}
	writing := req.action == "upload"
	if writing {
		stop()
	}
	if !s.enter(ss.repo.ID, writing) {
		w.Header().Set("Retry-After", "1")
		lfsError(w, http.StatusServiceUnavailable)
		return
	}
	defer s.leave(ss.repo.ID, writing)
	if h.MaxObjectSize == 0 {
		h.MaxObjectSize = delivery.DefaultLFSMaxObjectSize
	}
	switch req.action {
	case "batch":
		h.batch(ctx, w, ss, req)
	case "upload":
		err := s.disk.PutLFSObject(ctx, ss.repo, req.spec.OID, req.spec.Size, r.Body, h.MaxObjectSize, func(ctx context.Context) error {
			// Uploads can take minutes. Revalidate the signed ticket and its backing credential at publication.
			current, e := s.currentWriter(ctx, ss.repo)
			if e != nil {
				return e
			}
			if scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " "); strings.EqualFold(scheme, "Bearer") {
				if _, e = parseLFSTicket(token); e != nil {
					return errDenied
				}
			}
			key, e := s.store.Authorize(ctx, current, ss.kind, ss.fp, true)
			if e != nil {
				return e
			}
			if key != ss.credential {
				return errDenied
			}
			return nil
		})
		if app, ok := apperr.As(err); ok && app.Kind == apperr.KindConflict {
			lfsError(w, http.StatusConflict)
		} else if errors.Is(err, errDenied) || ok && (app.Kind == apperr.KindForbidden || app.Kind == apperr.KindNotFound) {
			lfsError(w, http.StatusForbidden)
		} else if errors.Is(err, delivery.ErrLFSObjectTooLarge) {
			lfsError(w, http.StatusRequestEntityTooLarge)
		} else if errors.Is(err, delivery.ErrLFSSizeMismatch) || errors.Is(err, delivery.ErrLFSDigestMismatch) {
			lfsError(w, http.StatusUnprocessableEntity)
		} else if err != nil {
			lfsError(w, http.StatusServiceUnavailable)
		} else {
			w.WriteHeader(http.StatusOK)
		}
	case "verify":
		found, size, err := s.disk.HasLFSObject(ctx, ss.repo, req.spec.OID)
		switch {
		case err != nil:
			lfsError(w, http.StatusServiceUnavailable)
		case !found:
			lfsError(w, http.StatusNotFound)
		case size != req.spec.Size:
			lfsError(w, http.StatusUnprocessableEntity)
		default:
			w.WriteHeader(http.StatusOK)
		}
	case "download":
		s.downloadLFS(ctx, w, ss.repo, req.spec.OID)
	}
}

func lfsError(w http.ResponseWriter, status int) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(delivery.LFSError{Message: http.StatusText(status)})
}

func parseLFSRequest(w http.ResponseWriter, r *http.Request) (lfsRequest, int) {
	path, target, ok := strings.Cut(r.URL.Path, lfsObjects)
	req := lfsRequest{path: path}
	if !ok || !strings.HasPrefix(path, "/") || r.URL.RawPath != "" || r.URL.RawQuery != "" {
		return req, http.StatusNotFound
	}
	if r.Method == http.MethodGet && delivery.ValidLFSOID(target) {
		req.operation, req.action, req.spec.OID = "download", "download", target
		return req, 0
	}
	if r.Method == http.MethodPut && delivery.ValidLFSOID(target) {
		// net/http also reports zero for requests with no length header.
		if r.ContentLength < 0 || r.ContentLength == 0 && r.Header.Get("Content-Length") == "" || len(r.TransferEncoding) != 0 {
			return req, http.StatusLengthRequired
		}
		req.operation, req.action = "upload", "upload"
		req.spec = delivery.LFSObjectSpec{OID: target, Size: r.ContentLength}
		return req, 0
	}
	if r.Method != http.MethodPost || target != "batch" && target != "verify" {
		return req, http.StatusNotFound
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != lfsMediaType && media != "application/json" {
		return req, http.StatusUnsupportedMediaType
	}
	req.action = target
	var dst any = &req.batch
	if target == "verify" {
		dst = &req.spec
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10))
	if err := decoder.Decode(dst); err != nil {
		if _, large := errors.AsType[*http.MaxBytesError](err); large {
			return req, http.StatusRequestEntityTooLarge
		}
		return req, http.StatusBadRequest
	}
	if !errors.Is(decoder.Decode(new(any)), io.EOF) {
		return req, http.StatusBadRequest
	}
	if target == "verify" {
		if !req.spec.Valid() {
			return req, http.StatusUnprocessableEntity
		}
		req.operation = "upload"
		return req, 0
	}
	b := req.batch
	if len(b.Objects) > 1000 {
		return req, http.StatusRequestEntityTooLarge
	}
	if b.Objects == nil || b.Operation != "upload" && b.Operation != "download" ||
		len(b.Transfers) != 0 && !slices.Contains(b.Transfers, "basic") || b.HashAlgo != "" && b.HashAlgo != "sha256" {
		return req, http.StatusUnprocessableEntity
	}
	req.operation = b.Operation
	return req, 0
}

func (h LFSHandler) batch(ctx context.Context, w http.ResponseWriter, ss session, req lfsRequest) {
	if !validLFSBase(h.BaseURL) {
		lfsError(w, http.StatusServiceUnavailable)
		return
	}
	base := strings.TrimRight(h.BaseURL, "/") + req.path + lfsObjects
	disk := h.Server.disk
	var refs map[string]bool
	if req.operation == "download" {
		var err error
		refs, err = disk.ReferencedLFSOIDs(ctx, ss.repo)
		if err != nil {
			lfsError(w, http.StatusServiceUnavailable)
			return
		}
	}
	result := delivery.LFSBatchResponse{Transfer: "basic", Objects: make([]delivery.LFSBatchObject, len(req.batch.Objects))}
	for i, spec := range req.batch.Objects {
		obj := &result.Objects[i]
		obj.OID, obj.Size = spec.OID, spec.Size
		switch {
		case !spec.Valid():
			obj.Error = &delivery.LFSError{Code: 422, Message: "Invalid object."}
			continue
		case req.operation == "download" && !refs[spec.OID]:
			obj.Error = &delivery.LFSError{Code: 404, Message: "Object not found."}
			continue
		}
		found, size, err := disk.HasLFSObject(ctx, ss.repo, spec.OID)
		switch {
		case err != nil:
			lfsError(w, http.StatusServiceUnavailable)
			return
		case found && size != spec.Size:
			obj.Error = &delivery.LFSError{Code: 422, Message: "Object size mismatch."}
		case req.operation == "download" && !found:
			obj.Error = &delivery.LFSError{Code: 404, Message: "Object not found."}
		case req.operation == "download":
			obj.Authenticated = true
			obj.Actions = &delivery.LFSActions{Download: ss.lfsAction(base+spec.OID, "download", "download", spec)}
		case !found && spec.Size > h.MaxObjectSize:
			obj.Error = &delivery.LFSError{Code: 413, Message: "Object too large."}
		case !found:
			obj.Authenticated = true
			obj.Actions = &delivery.LFSActions{
				Upload: ss.lfsAction(base+spec.OID, "upload", "upload", spec),
				Verify: ss.lfsAction(base+"verify", "upload", "verify", spec),
			}
		}
	}
	_ = json.NewEncoder(w).Encode(result)
}

func (s *Server) downloadLFS(ctx context.Context, w http.ResponseWriter, repo delivery.Repository, oid string) {
	// A ref can disappear between batch negotiation and the actual GET.
	refs, err := s.disk.ReferencedLFSOIDs(ctx, repo)
	if err != nil {
		lfsError(w, http.StatusServiceUnavailable)
		return
	}
	if !refs[oid] {
		lfsError(w, http.StatusNotFound)
		return
	}
	file, size, err := s.disk.OpenLFSObject(ctx, repo, oid)
	if errors.Is(err, delivery.ErrLFSObjectNotFound) {
		lfsError(w, http.StatusNotFound)
		return
	}
	if err != nil {
		lfsError(w, http.StatusServiceUnavailable)
		return
	}
	defer func() { _ = file.Close() }()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	if n, err := io.Copy(w, file); err != nil || n != size {
		// Appending an error response would corrupt a partially downloaded object.
		panic(http.ErrAbortHandler)
	}
}
