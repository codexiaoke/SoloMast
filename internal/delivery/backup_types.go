package delivery

import (
	"encoding/json"
	"time"
)

// BackupManifest pins the Git and collaboration data captured under one writer lease.
type BackupManifest struct {
	Version         string               `json:"version"`
	BackupID        string               `json:"backupId"`
	WorkspaceID     string               `json:"workspaceId"`
	RepositoryID    string               `json:"repositoryId"`
	RepositoryName  string               `json:"repositoryName"`
	DefaultBranch   string               `json:"defaultBranch"`
	ObjectFormat    string               `json:"objectFormat"`
	CreatedAt       time.Time            `json:"createdAt"`
	Refs            []Ref                `json:"refs"`
	BundleSHA256    string               `json:"bundleSha256"`
	BundleSize      int64                `json:"bundleSize"`
	EmptyRepository bool                 `json:"emptyRepository"`
	MetadataSHA256  string               `json:"metadataSha256,omitempty"`
	LFSObjects      []BackupFileChecksum `json:"lfsObjects"`
	Attachments     []BackupFileChecksum `json:"attachments"`
	Notes           []string             `json:"notes"`
}

// BackupFileChecksum binds a path within its asset directory to the exact archived bytes.
type BackupFileChecksum struct {
	RelativePath string `json:"relativePath"`
	OID          string `json:"oid,omitempty"`
	Size         int64  `json:"size"`
	SHA256       string `json:"sha256"`
}

// BackupVerification distinguishes file integrity from a successful Git restore drill.
type BackupVerification struct {
	BackupID         string   `json:"backupId"`
	Valid            bool     `json:"valid"`
	FsckPassed       bool     `json:"fsckPassed"`
	RefCount         int      `json:"refCount"`
	SampledBlobCount int      `json:"sampledBlobCount"`
	ChecksumMatches  bool     `json:"checksumMatches"`
	Errors           []string `json:"errors"`
}

// RestorePreview describes how publishing a recovery point would change the target.
type RestorePreview struct {
	BackupID             string    `json:"backupId"`
	TargetRepositoryID   string    `json:"targetRepositoryId"`
	Overwrite            bool      `json:"overwrite"`
	AddedRefs            []Ref     `json:"addedRefs"`
	UpdatedRefs          []RefDiff `json:"updatedRefs"`
	RemovedRefs          []Ref     `json:"removedRefs"`
	ObjectFormatMismatch bool      `json:"objectFormatMismatch"`
}

// RefDiff preserves both tips so an overwrite review can identify displaced history.
type RefDiff struct {
	Name       string `json:"name"`
	CurrentOID string `json:"currentOid"`
	BackupOID  string `json:"backupOid"`
}

// ExportManifest describes a portable archive without depending on the hosting database.
type ExportManifest struct {
	RepositoryID    string    `json:"repositoryId"`
	RepositoryName  string    `json:"repositoryName"`
	DefaultBranch   string    `json:"defaultBranch"`
	ObjectFormat    string    `json:"objectFormat"`
	Refs            []Ref     `json:"refs"`
	GeneratedAt     time.Time `json:"generatedAt"`
	BundleFile      string    `json:"bundleFile"`
	MetadataFile    string    `json:"metadataFile"`
	LFSCount        int       `json:"lfsCount"`
	AttachmentCount int       `json:"attachmentCount"`
}

// Keep the portable JSON spelling local to these documents. Ref itself is
// already used by the existing Git control protocol.
type archiveRef struct {
	Name string `json:"name"`
	OID  string `json:"oid"`
}

func archiveRefs(refs []Ref) []archiveRef {
	result := make([]archiveRef, len(refs))
	for i, ref := range refs {
		result[i] = archiveRef(ref)
	}
	return result
}

// MarshalJSON keeps the backup inventory independent of the control protocol.
func (m BackupManifest) MarshalJSON() ([]byte, error) {
	type manifest BackupManifest
	return json.Marshal(struct {
		manifest
		Refs []archiveRef `json:"refs"`
	}{manifest(m), archiveRefs(m.Refs)})
}

// MarshalJSON uses the backup inventory format for the portable export too.
func (m ExportManifest) MarshalJSON() ([]byte, error) {
	type manifest ExportManifest
	return json.Marshal(struct {
		manifest
		Refs []archiveRef `json:"refs"`
	}{manifest(m), archiveRefs(m.Refs)})
}

// MarshalJSON gives all three sets of changed refs the same field spelling.
func (p RestorePreview) MarshalJSON() ([]byte, error) {
	type preview RestorePreview
	return json.Marshal(struct {
		preview
		AddedRefs   []archiveRef `json:"addedRefs"`
		RemovedRefs []archiveRef `json:"removedRefs"`
	}{preview(p), archiveRefs(p.AddedRefs), archiveRefs(p.RemovedRefs)})
}
