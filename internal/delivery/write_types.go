package delivery

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// CommitIdentity requires a timestamp so retries can reproduce the same Git object.
type CommitIdentity CommitPerson

// Valid rejects fields that could inject or truncate a Git identity header.
func (i CommitIdentity) Valid() bool {
	for _, field := range []string{i.Name, i.Email} {
		if strings.TrimSpace(field) == "" || !utf8.ValidString(field) ||
			strings.ContainsAny(field, "<>") || strings.IndexFunc(field, unicode.IsControl) >= 0 {
			return false
		}
	}
	return !i.When.IsZero()
}

// FileOperationKind distinguishes a new file from an intentional replacement.
type FileOperationKind string

const (
	// FileCreate requires an unused path.
	FileCreate FileOperationKind = "create"
	// FileUpdate preserves the existing executable bit unless a mode is supplied.
	FileUpdate FileOperationKind = "update"
	// FileDelete removes one file without recursively deleting directories.
	FileDelete FileOperationKind = "delete"
)

// FileOperation optionally pins the blob the editor originally displayed.
type FileOperation struct {
	Kind            FileOperationKind `json:"kind"`
	Path            string            `json:"path"`
	Content         []byte            `json:"content,omitempty"`
	ExpectedBlobOID string            `json:"expectedBlobOid,omitempty"`
	Mode            string            `json:"mode,omitempty"`
}

// WebCommitRequest binds an entire edit batch to one original snapshot.
type WebCommitRequest struct {
	Branch          string          `json:"branch"`
	ExpectedHeadOID string          `json:"expectedHeadOid"`
	CreateBranch    bool            `json:"createBranch"`
	BaseRef         string          `json:"baseRef,omitempty"`
	Message         string          `json:"message"`
	Author          CommitIdentity  `json:"author"`
	Committer       CommitIdentity  `json:"committer"`
	Operations      []FileOperation `json:"operations"`
}

// WebCommitResult leaves BaseOID empty only for a root commit.
type WebCommitResult struct {
	Branch    string `json:"branch"`
	BaseOID   string `json:"baseOid"`
	CommitOID string `json:"commitOid"`
	TreeOID   string `json:"treeOid"`
}

// BranchMutation uses StartRef for creation and ExpectedOID for deletion.
type BranchMutation struct {
	Name        string `json:"name"`
	StartRef    string `json:"startRef,omitempty"`
	ExpectedOID string `json:"expectedOid,omitempty"`
}

// TagMutation pins deletion to the tag object itself, even for annotated tags.
type TagMutation struct {
	Name        string         `json:"name"`
	TargetRef   string         `json:"targetRef,omitempty"`
	Annotated   bool           `json:"annotated"`
	Message     string         `json:"message,omitempty"`
	Tagger      CommitIdentity `json:"tagger"`
	ExpectedOID string         `json:"expectedOid,omitempty"`
}

// CherryPickRequest selects a one-based parent when replaying a merge.
type CherryPickRequest struct {
	TargetBranch    string         `json:"targetBranch"`
	ExpectedHeadOID string         `json:"expectedHeadOid"`
	CommitRef       string         `json:"commitRef"`
	MainlineParent  int            `json:"mainlineParent,omitempty"`
	Committer       CommitIdentity `json:"committer"`
	MessageOverride string         `json:"messageOverride,omitempty"`
}

// CherryPickResult links the replay to its original commit.
type CherryPickResult struct {
	Branch          string `json:"branch"`
	SourceCommitOID string `json:"sourceCommitOid"`
	NewCommitOID    string `json:"newCommitOid"`
	TreeOID         string `json:"treeOid"`
}

// MergeStrategy selects the parent structure of a merged pull request.
type MergeStrategy string

const (
	// MergeCommit preserves both reviewed tips as parents.
	MergeCommit MergeStrategy = "merge"
	// MergeSquash publishes the combined changes as one single-parent commit.
	MergeSquash MergeStrategy = "squash"
	// MergeRebase replays each source-only commit onto the target.
	MergeRebase MergeStrategy = "rebase"
)

// MergeCheckResult ties a merge preview to both exact inputs.
type MergeCheckResult struct {
	RebaseBlocker string   `json:"rebaseBlocker,omitempty"`
	BaseOID       string   `json:"baseOid"`
	HeadOID       string   `json:"headOid"`
	MergeBaseOID  string   `json:"mergeBaseOid"`
	Mergeable     bool     `json:"mergeable"`
	TreeOID       string   `json:"treeOid,omitempty"`
	ConflictFiles []string `json:"conflictFiles,omitempty"`
}

// MergeRequest binds approval to specific source and target versions.
type MergeRequest struct {
	// The host captures this version under both leases, never from caller-supplied JSON.
	SourceSnapshot       *Repository    `json:"-"`
	ContributionAuthorID string         `json:"-"`
	PullRequestID        string         `json:"pullRequestId"`
	OperationID          string         `json:"operationId"`
	PolicyVersion        int64          `json:"policyVersion"`
	Strategy             MergeStrategy  `json:"strategy"`
	SourceBranch         string         `json:"sourceBranch"`
	ExpectedHeadOID      string         `json:"expectedHeadOid"`
	TargetBranch         string         `json:"targetBranch"`
	ExpectedBaseOID      string         `json:"expectedBaseOid"`
	Message              string         `json:"message"`
	Author               CommitIdentity `json:"author"`
	Committer            CommitIdentity `json:"committer"`
}

// MergeResult retains the reviewed tips after the target has moved.
type MergeResult struct {
	Strategy       MergeStrategy   `json:"strategy"`
	TargetBranch   string          `json:"targetBranch"`
	BaseOID        string          `json:"baseOid"`
	HeadOID        string          `json:"headOid"`
	ResultOID      string          `json:"resultOid"`
	RebasedCommits []RebasedCommit `json:"rebasedCommits,omitempty"`
}

// RebasedCommit preserves the old-to-new mapping for review and reversal.
type RebasedCommit struct {
	OldOID string `json:"oldOid"`
	NewOID string `json:"newOid"`
}

// RevertRequest can send the inverse change to a new branch for review.
type RevertRequest struct {
	TargetBranch    string         `json:"targetBranch"`
	ExpectedHeadOID string         `json:"expectedHeadOid"`
	CreateBranch    string         `json:"createBranch,omitempty"`
	CommitRef       string         `json:"commitRef"`
	MainlineParent  int            `json:"mainlineParent,omitempty"`
	Message         string         `json:"message"`
	Author          CommitIdentity `json:"author"`
	Committer       CommitIdentity `json:"committer"`
}

// RevertResult identifies the inverse commit without rewriting history.
type RevertResult struct {
	Branch       string `json:"branch"`
	RevertedOID  string `json:"revertedOid"`
	NewCommitOID string `json:"newCommitOid"`
	TreeOID      string `json:"treeOid"`
}
