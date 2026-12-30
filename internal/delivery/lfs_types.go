package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"regexp"
	"time"
)

// DefaultLFSMaxObjectSize bounds uploads when no smaller or larger limit is configured.
const DefaultLFSMaxObjectSize int64 = 2 << 30

var (
	// ErrLFSInvalidOID rejects noncanonical digests before any path lookup.
	ErrLFSInvalidOID = errors.New("invalid LFS object ID")
	// ErrLFSObjectNotFound indicates that the repository has no such object.
	ErrLFSObjectNotFound = errors.New("LFS object not found")
	// ErrLFSSizeMismatch indicates a missing or inconsistent byte count.
	ErrLFSSizeMismatch = errors.New("LFS object size mismatch")
	// ErrLFSDigestMismatch rejects content that does not hash to the requested ID.
	ErrLFSDigestMismatch = errors.New("LFS object digest mismatch")
	// ErrLFSObjectTooLarge indicates that an upload exceeds the configured limit.
	ErrLFSObjectTooLarge = errors.New("LFS object too large")

	lfsOIDPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// ValidLFSOID accepts only canonical SHA-256 object names.
func ValidLFSOID(oid string) bool { return lfsOIDPattern.MatchString(oid) }

// LFSObjectSpec binds a transfer to its expected content and byte count.
type LFSObjectSpec struct {
	OID  string `json:"oid"`
	Size int64  `json:"size"`
}

// Valid allows zero-byte objects but rejects ambiguous digests and negative lengths.
func (o LFSObjectSpec) Valid() bool { return ValidLFSOID(o.OID) && o.Size >= 0 }

// UnmarshalJSON distinguishes a real empty object from an omitted or null size.
func (o *LFSObjectSpec) UnmarshalJSON(data []byte) error {
	var wire struct {
		OID  string `json:"oid"`
		Size *int64 `json:"size"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	if wire.Size == nil {
		return ErrLFSSizeMismatch
	}
	*o = LFSObjectSpec{OID: wire.OID, Size: *wire.Size}
	return nil
}

// LFSRef is a client hint, never proof that the requested objects are reachable.
type LFSRef struct {
	Name string `json:"name"`
}

// LFSBatchRequest carries the client's transfer preferences.
type LFSBatchRequest struct {
	Operation string          `json:"operation"`
	Transfers []string        `json:"transfers,omitempty"`
	Objects   []LFSObjectSpec `json:"objects"`
	Ref       *LFSRef         `json:"ref,omitempty"`
	HashAlgo  string          `json:"hash_algo,omitempty"`
}

// LFSBatchResponse preserves request order even when individual objects are unavailable.
type LFSBatchResponse struct {
	Transfer string           `json:"transfer"`
	Objects  []LFSBatchObject `json:"objects"`
}

// LFSBatchObject omits actions when an upload is already complete.
type LFSBatchObject struct {
	OID           string      `json:"oid"`
	Size          int64       `json:"size"`
	Authenticated bool        `json:"authenticated,omitempty"`
	Actions       *LFSActions `json:"actions,omitempty"`
	Error         *LFSError   `json:"error,omitempty"`
}

// LFSActions limits Basic transfers to the actions granted by the server.
type LFSActions struct {
	Download *LFSAction `json:"download,omitempty"`
	Upload   *LFSAction `json:"upload,omitempty"`
	Verify   *LFSAction `json:"verify,omitempty"`
}

// LFSAction is also the discovery response for git-lfs-authenticate.
type LFSAction struct {
	Href      string            `json:"href"`
	Header    map[string]string `json:"header"`
	ExpiresIn int               `json:"expires_in"`
}

// LFSError exposes only protocol-safe messages.
type LFSError struct {
	Code    int    `json:"code,omitempty"`
	Message string `json:"message"`
}

// LFSAuthTokenClaims pins both identities so a credential cannot be rebound mid-transfer.
type LFSAuthTokenClaims struct {
	WorkspaceID  string    `json:"workspaceId"`
	RepositoryID string    `json:"repositoryId"`
	UserID       string    `json:"userId"`
	CredentialID string    `json:"credentialId"`
	Operation    string    `json:"operation"`
	ExpiresAt    time.Time `json:"expiresAt"`
}

// LFSGCResult counts only canonical, published objects.
type LFSGCResult struct {
	ScannedObjects, RetainedObjects, DeletedObjects int
	ReclaimedBytes                                  int64
}

// LFSStorage keeps object existence separate from permission to download its contents.
type LFSStorage interface {
	PutLFSObject(ctx context.Context, repo Repository, oid string, expectedSize int64, body io.Reader, maxObjectSize int64, beforePublish func(context.Context) error) error
	OpenLFSObject(ctx context.Context, repo Repository, oid string) (*os.File, int64, error)
	HasLFSObject(ctx context.Context, repo Repository, oid string) (bool, int64, error)
	ReferencedLFSOIDs(ctx context.Context, repo Repository) (map[string]bool, error)
	MissingLFSObjects(ctx context.Context, repo Repository, extraOIDs ...string) ([]LFSPointerRef, error)
	GCLFSObjects(ctx context.Context, repo Repository, gracePeriod time.Duration, keepOIDs map[string]bool) (LFSGCResult, error)
}
