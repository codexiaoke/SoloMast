package delivery

import (
	"context"
	"io"
	"time"
)

// BranchInfo compares a branch tip to the current default branch.
type BranchInfo struct {
	Name        string    `json:"name"`
	OID         string    `json:"oid"`
	IsDefault   bool      `json:"isDefault"`
	Ahead       int       `json:"ahead"`
	Behind      int       `json:"behind"`
	CommittedAt time.Time `json:"committedAt"`
	Subject     string    `json:"subject"`
}

// TagInfo retains the tag object separately from its target.
type TagInfo struct {
	Name      string    `json:"name"`
	OID       string    `json:"oid"`
	TargetOID string    `json:"targetOid"`
	Annotated bool      `json:"annotated"`
	Tagger    string    `json:"tagger"`
	TaggedAt  time.Time `json:"taggedAt"`
	Message   string    `json:"message"`
}

// TreeEntry preserves Git modes and gitlinks without following symlinks.
type TreeEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Mode string `json:"mode"`
	Type string `json:"type"`
	OID  string `json:"oid"`
	Size int64  `json:"size"`
}

// TreeListing pins a directory to a commit for subsequent reads.
type TreeListing struct {
	CommitOID string      `json:"commitOid"`
	Path      string      `json:"path"`
	Entries   []TreeEntry `json:"entries"`
}

// BlobContent omits binary data and flags incomplete text.
type BlobContent struct {
	CommitOID string `json:"commitOid"`
	Path      string `json:"path"`
	OID       string `json:"oid"`
	Size      int64  `json:"size"`
	Binary    bool   `json:"binary"`
	Truncated bool   `json:"truncated"`
	Content   string `json:"content"`
}

// CommitPerson records the identity and timestamp from Git history.
type CommitPerson struct {
	Name  string    `json:"name"`
	Email string    `json:"email"`
	When  time.Time `json:"when"`
}

// CommitInfo retains every parent in commit order.
type CommitInfo struct {
	OID       string       `json:"oid"`
	Parents   []string     `json:"parents"`
	Author    CommitPerson `json:"author"`
	Committer CommitPerson `json:"committer"`
	Subject   string       `json:"subject"`
	Body      string       `json:"body"`
}

// CommitPage keeps the original tip stable across page requests.
type CommitPage struct {
	CommitOID  string       `json:"commitOid"`
	Items      []CommitInfo `json:"items"`
	NextCursor string       `json:"nextCursor"`
}

// DiffFileStat uses the destination path for renames and copies.
type DiffFileStat struct {
	Path      string `json:"path"`
	OldPath   string `json:"oldPath"`
	Status    string `json:"status"`
	Binary    bool   `json:"binary"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
}

// CompareResult retains both requested endpoints even for merge-base comparisons.
type CompareResult struct {
	BaseOID      string         `json:"baseOid"`
	HeadOID      string         `json:"headOid"`
	MergeBaseOID string         `json:"mergeBaseOid"`
	ThreeDot     bool           `json:"threeDot"`
	Files        []DiffFileStat `json:"files"`
	Patch        string         `json:"patch"`
	Truncated    bool           `json:"truncated"`
}

// CommitDetail compares a commit to its first parent or the empty tree.
type CommitDetail struct {
	Commit    CommitInfo     `json:"commit"`
	Files     []DiffFileStat `json:"files"`
	Patch     string         `json:"patch"`
	Truncated bool           `json:"truncated"`
}

// SearchMatch uses one-based line numbers in the requested snapshot.
type SearchMatch struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

// SearchResult reports the binary exclusion policy independently of text truncation.
type SearchResult struct {
	CommitOID     string        `json:"commitOid"`
	Query         string        `json:"query"`
	Matches       []SearchMatch `json:"matches"`
	Truncated     bool          `json:"truncated"`
	SkippedBinary bool          `json:"skippedBinary"`
}

// BlameLine links a current line to its originating commit and line number.
type BlameLine struct {
	Line        int       `json:"line"`
	OrigLine    int       `json:"origLine"`
	CommitOID   string    `json:"commitOid"`
	AuthorName  string    `json:"authorName"`
	AuthorEmail string    `json:"authorEmail"`
	AuthorTime  time.Time `json:"authorTime"`
	Summary     string    `json:"summary"`
	Text        string    `json:"text"`
}

// BlameResult keeps line attribution tied to the selected file revision.
type BlameResult struct {
	CommitOID string      `json:"commitOid"`
	Path      string      `json:"path"`
	Lines     []BlameLine `json:"lines"`
}

// CommitLogOptions uses an opaque cursor and a literal author filter.
type CommitLogOptions struct {
	Path   string `json:"path"`
	Author string `json:"author"`
	Limit  int    `json:"limit"`
	Cursor string `json:"cursor"`
}

// CompareOptions selects the snapshots and an optional path for the patch.
type CompareOptions struct {
	Base     string `json:"base"`
	Head     string `json:"head"`
	ThreeDot bool   `json:"threeDot"`
	Path     string `json:"path"`
}

// SearchOptions restricts a literal text search to an optional subtree.
type SearchOptions struct {
	Query      string `json:"query"`
	PathPrefix string `json:"pathPrefix"`
	IgnoreCase bool   `json:"ignoreCase"`
	Limit      int    `json:"limit"`
}

// ArchiveFormat restricts downloads to the built-in source formats.
type ArchiveFormat string

const (
	// ArchiveZIP is suitable for desktop extraction.
	ArchiveZIP ArchiveFormat = "zip"
	// ArchiveTarGz retains Unix metadata in a compressed tarball.
	ArchiveTarGz ArchiveFormat = "tar.gz"
)

// LanguageStat summarizes a detected source language's byte share at one revision.
type LanguageStat struct {
	Name       string  `json:"name"`
	Color      string  `json:"color"`
	Bytes      int64   `json:"bytes"`
	Percentage float64 `json:"percentage"`
}

// ContributorStat summarizes one commit author's contribution count without exposing emails.
type ContributorStat struct {
	Name    string `json:"name"`
	Commits int    `json:"commits"`
}

// CommunityProfile detects standard root-level governance and documentation files.
type CommunityProfile struct {
	ReadmePath        string `json:"readmePath,omitempty"`
	LicensePath       string `json:"licensePath,omitempty"`
	LicenseName       string `json:"licenseName,omitempty"`
	ContributingPath  string `json:"contributingPath,omitempty"`
	SecurityPath      string `json:"securityPath,omitempty"`
	CodeOfConductPath string `json:"codeOfConductPath,omitempty"`
}

// RepositoryInsights aggregates language breakdown, contributors, commit count and community files.
type RepositoryInsights struct {
	CommitOID         string            `json:"commitOid"`
	CommitCount       int               `json:"commitCount"`
	CommitCountCapped bool              `json:"commitCountCapped"`
	Languages         []LanguageStat    `json:"languages"`
	Contributors      []ContributorStat `json:"contributors"`
	ContributorCount  int               `json:"contributorCount"`
	Community         CommunityProfile  `json:"community"`
}

// BrowseHosting reads public refs of an already authorized repository.
type BrowseHosting interface {
	Branches(context.Context, Repository) ([]BranchInfo, error)
	Tags(context.Context, Repository) ([]TagInfo, error)
	Tree(context.Context, Repository, string, string) (TreeListing, error)
	Blob(context.Context, Repository, string, string, int64) (BlobContent, error)
	Commits(context.Context, Repository, string, CommitLogOptions) (CommitPage, error)
	CommitDetail(context.Context, Repository, string) (CommitDetail, error)
	Compare(context.Context, Repository, CompareOptions) (CompareResult, error)
	Search(context.Context, Repository, string, SearchOptions) (SearchResult, error)
	Blame(context.Context, Repository, string, string) (BlameResult, error)
	Insights(context.Context, Repository, string) (RepositoryInsights, error)
	Archive(context.Context, Repository, string, ArchiveFormat, io.Writer) error
}
