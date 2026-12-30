package delivery

import (
	"encoding/json"
	"errors"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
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
	PreviewToken         string    `json:"previewToken"`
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

// AttachmentExportItem binds an authorized registration to its exact bytes.
type AttachmentExportItem struct {
	ID        string `json:"id"`
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"sizeBytes"`
}

// ExportSelection keeps the visible collaboration projection and file allowlist together.
type ExportSelection struct {
	Metadata    json.RawMessage        `json:"metadata"`
	Attachments []AttachmentExportItem `json:"attachments"`
}

// SelectExport derives the file allowlist from the same database snapshot as the release metadata.
func SelectExport(data json.RawMessage, drafts bool) (ExportSelection, error) {
	out := ExportSelection{Metadata: data}
	if len(data) == 0 {
		return out, nil
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		return out, err
	}
	if doc["releases"] == nil {
		return out, nil
	}
	var releases []json.RawMessage
	if err := json.Unmarshal(doc["releases"], &releases); err != nil {
		return out, err
	}
	visible := make([]json.RawMessage, 0, len(releases))
	for _, raw := range releases {
		var rel struct {
			Draft       bool                   `json:"draft"`
			Attachments []AttachmentExportItem `json:"attachments"`
		}
		if err := json.Unmarshal(raw, &rel); err != nil {
			return out, err
		}
		if !drafts && rel.Draft {
			continue
		}
		visible = append(visible, raw)
		for _, item := range rel.Attachments {
			if !id.ValidGitAttachment(item.ID) || !(AttachmentDigest{SizeBytes: item.SizeBytes, SHA256: item.SHA256}).Valid() {
				return out, errors.New("invalid attachment inventory")
			}
			out.Attachments = append(out.Attachments, item)
		}
	}
	if len(visible) == len(releases) {
		return out, nil
	}
	var err error
	doc["releases"], err = json.Marshal(visible)
	if err != nil {
		return out, err
	}
	out.Metadata, err = json.Marshal(doc)
	return out, err
}

// CheckAttachments rejects a backup that cannot supply every active release file.
func (m BackupManifest) CheckAttachments(items []AttachmentExportItem) error {
	archived := make(map[string]BackupFileChecksum, len(m.Attachments))
	for _, file := range m.Attachments {
		archived[file.RelativePath] = file
	}
	for _, item := range items {
		f, ok := archived[item.ID]
		if !ok || f.SHA256 != item.SHA256 || f.Size != item.SizeBytes {
			return apperr.Conflict("RESTORE_ATTACHMENT_CONFLICT", "An active attachment is missing or differs from the backup.")
		}
	}
	return nil
}
