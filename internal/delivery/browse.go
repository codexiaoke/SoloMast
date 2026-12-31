package delivery

import (
	"context"
	"io"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// PublicRepository limits anonymous metadata to the fields published with the code.
type PublicRepository struct {
	ID, WorkspaceID, Name, Description, Homepage, DefaultBranch string
	Topics                                                      []string
	StarCount, ForkCount                                        int64
	Archived                                                    bool
	ClonePath                                                   string
	CreatedAt, UpdatedAt                                        time.Time
}

func (s *Service) browseRepo(ctx context.Context, a Scope, repo string) (Repository, error) {
	r, err := s.Get(ctx, a, repo)
	if err != nil {
		return Repository{}, err
	}
	return r, r.ready()
}

func (s *Service) publicRepo(ctx context.Context, ws, name string) (Repository, error) {
	if _, err := id.ParseWorkspace(ws); err != nil || !ValidName(name) {
		return Repository{}, Missing()
	}
	// Recheck the current path and visibility on every read, including cursor and OID requests.
	r, err := s.store.ByName(ctx, ws, name)
	if err != nil {
		if app, ok := apperr.As(err); ok && app.Kind == apperr.KindNotFound {
			return Repository{}, Missing()
		}
		return Repository{}, Offline(err)
	}
	if r.State != "ready" || r.DeletedAt != nil || r.Visibility != "public" {
		return Repository{}, Missing()
	}
	return r, nil
}

// PublicRepository exposes only the current public clone path and display metadata.
func (s *Service) PublicRepository(ctx context.Context, ws, name string) (PublicRepository, error) {
	r, err := s.publicRepo(ctx, ws, name)
	if err != nil {
		return PublicRepository{}, err
	}
	r, err = s.enrichOne(ctx, "", r)
	if err != nil {
		return PublicRepository{}, err
	}
	topics := r.Topics
	if topics == nil {
		topics = []string{}
	}
	return PublicRepository{
		ID: r.ID, WorkspaceID: r.WorkspaceID, Name: r.Name, Description: r.Description, Homepage: r.Homepage,
		Topics: topics, StarCount: r.StarCount, ForkCount: r.ForkCount,
		DefaultBranch: r.DefaultBranch, Archived: r.ArchivedAt != nil,
		ClonePath: "/" + r.WorkspaceID + "/" + r.Name + ".git",
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}, nil
}

func browseResult[T any](v T, err error) (T, error) {
	if err != nil {
		var zero T
		return zero, hostError(err)
	}
	return v, nil
}

// Branches lists branch tips and their divergence for an authorized reader.
func (s *Service) Branches(ctx context.Context, a Scope, repo string) ([]BranchInfo, error) {
	r, err := s.browseRepo(ctx, a, repo)
	if err != nil {
		return nil, err
	}
	return browseResult(s.host.Branches(ctx, r))
}

// PublicBranches lists branch tips and their divergence for a public repository.
func (s *Service) PublicBranches(ctx context.Context, ws, name string) ([]BranchInfo, error) {
	r, err := s.publicRepo(ctx, ws, name)
	if err != nil {
		return nil, err
	}
	return browseResult(s.host.Branches(ctx, r))
}

// Tags lists tags with annotation and target details for an authorized reader.
func (s *Service) Tags(ctx context.Context, a Scope, repo string) ([]TagInfo, error) {
	r, err := s.browseRepo(ctx, a, repo)
	if err != nil {
		return nil, err
	}
	return browseResult(s.host.Tags(ctx, r))
}

// PublicTags lists tags with annotation and target details for a public repository.
func (s *Service) PublicTags(ctx context.Context, ws, name string) ([]TagInfo, error) {
	r, err := s.publicRepo(ctx, ws, name)
	if err != nil {
		return nil, err
	}
	return browseResult(s.host.Tags(ctx, r))
}

// Tree lists a directory at a visible revision for an authorized reader.
func (s *Service) Tree(ctx context.Context, a Scope, repo string, ref, path string) (TreeListing, error) {
	r, err := s.browseRepo(ctx, a, repo)
	if err != nil {
		return TreeListing{}, err
	}
	return browseResult(s.host.Tree(ctx, r, ref, path))
}

// PublicTree lists a directory at a visible revision for a public repository.
func (s *Service) PublicTree(ctx context.Context, ws, name string, ref, path string) (TreeListing, error) {
	r, err := s.publicRepo(ctx, ws, name)
	if err != nil {
		return TreeListing{}, err
	}
	return browseResult(s.host.Tree(ctx, r, ref, path))
}

// Blob reads a bounded file preview for an authorized reader.
func (s *Service) Blob(ctx context.Context, a Scope, repo string, ref, path string, maxBytes int64) (BlobContent, error) {
	r, err := s.browseRepo(ctx, a, repo)
	if err != nil {
		return BlobContent{}, err
	}
	return browseResult(s.host.Blob(ctx, r, ref, path, maxBytes))
}

// PublicBlob reads a bounded file preview for a public repository.
func (s *Service) PublicBlob(ctx context.Context, ws, name string, ref, path string, maxBytes int64) (BlobContent, error) {
	r, err := s.publicRepo(ctx, ws, name)
	if err != nil {
		return BlobContent{}, err
	}
	return browseResult(s.host.Blob(ctx, r, ref, path, maxBytes))
}

// Commits pages through history from a pinned tip for an authorized reader.
func (s *Service) Commits(ctx context.Context, a Scope, repo string, ref string, opts CommitLogOptions) (CommitPage, error) {
	r, err := s.browseRepo(ctx, a, repo)
	if err != nil {
		return CommitPage{}, err
	}
	return browseResult(s.host.Commits(ctx, r, ref, opts))
}

// PublicCommits pages through history from a pinned tip for a public repository.
func (s *Service) PublicCommits(ctx context.Context, ws, name string, ref string, opts CommitLogOptions) (CommitPage, error) {
	r, err := s.publicRepo(ctx, ws, name)
	if err != nil {
		return CommitPage{}, err
	}
	return browseResult(s.host.Commits(ctx, r, ref, opts))
}

// CommitDetail reads a commit and its first-parent changes for an authorized reader.
func (s *Service) CommitDetail(ctx context.Context, a Scope, repo string, ref string) (CommitDetail, error) {
	r, err := s.browseRepo(ctx, a, repo)
	if err != nil {
		return CommitDetail{}, err
	}
	return browseResult(s.host.CommitDetail(ctx, r, ref))
}

// PublicCommitDetail reads a commit and its first-parent changes for a public repository.
func (s *Service) PublicCommitDetail(ctx context.Context, ws, name string, ref string) (CommitDetail, error) {
	r, err := s.publicRepo(ctx, ws, name)
	if err != nil {
		return CommitDetail{}, err
	}
	return browseResult(s.host.CommitDetail(ctx, r, ref))
}

// Compare compares snapshots or changes since their merge base for an authorized reader.
func (s *Service) Compare(ctx context.Context, a Scope, repo string, opts CompareOptions) (CompareResult, error) {
	r, err := s.browseRepo(ctx, a, repo)
	if err != nil {
		return CompareResult{}, err
	}
	return browseResult(s.host.Compare(ctx, r, opts))
}

// PublicCompare compares snapshots or changes since their merge base for a public repository.
func (s *Service) PublicCompare(ctx context.Context, ws, name string, opts CompareOptions) (CompareResult, error) {
	r, err := s.publicRepo(ctx, ws, name)
	if err != nil {
		return CompareResult{}, err
	}
	return browseResult(s.host.Compare(ctx, r, opts))
}

// Search searches a snapshot for literal text for an authorized reader.
func (s *Service) Search(ctx context.Context, a Scope, repo string, ref string, opts SearchOptions) (SearchResult, error) {
	r, err := s.browseRepo(ctx, a, repo)
	if err != nil {
		return SearchResult{}, err
	}
	return browseResult(s.host.Search(ctx, r, ref, opts))
}

// PublicSearch searches a snapshot for literal text for a public repository.
func (s *Service) PublicSearch(ctx context.Context, ws, name string, ref string, opts SearchOptions) (SearchResult, error) {
	r, err := s.publicRepo(ctx, ws, name)
	if err != nil {
		return SearchResult{}, err
	}
	return browseResult(s.host.Search(ctx, r, ref, opts))
}

// Blame reads the origin of each line in a text file for an authorized reader.
func (s *Service) Blame(ctx context.Context, a Scope, repo string, ref, path string) (BlameResult, error) {
	r, err := s.browseRepo(ctx, a, repo)
	if err != nil {
		return BlameResult{}, err
	}
	return browseResult(s.host.Blame(ctx, r, ref, path))
}

// PublicBlame reads the origin of each line in a text file for a public repository.
func (s *Service) PublicBlame(ctx context.Context, ws, name string, ref, path string) (BlameResult, error) {
	r, err := s.publicRepo(ctx, ws, name)
	if err != nil {
		return BlameResult{}, err
	}
	return browseResult(s.host.Blame(ctx, r, ref, path))
}

// Insights aggregates languages, contributors, commit count and community files for an authorized reader.
func (s *Service) Insights(ctx context.Context, a Scope, repo, ref string) (RepositoryInsights, error) {
	r, err := s.browseRepo(ctx, a, repo)
	if err != nil {
		return RepositoryInsights{}, err
	}
	return browseResult(s.host.Insights(ctx, r, ref))
}

// PublicInsights aggregates languages, contributors, commit count and community files for a public repository.
func (s *Service) PublicInsights(ctx context.Context, ws, name, ref string) (RepositoryInsights, error) {
	r, err := s.publicRepo(ctx, ws, name)
	if err != nil {
		return RepositoryInsights{}, err
	}
	return browseResult(s.host.Insights(ctx, r, ref))
}

// Archive streams a reachable snapshot to the caller for an authorized reader.
func (s *Service) Archive(ctx context.Context, a Scope, repo string, ref string, format ArchiveFormat, w io.Writer) error {
	r, err := s.browseRepo(ctx, a, repo)
	if err != nil {
		return err
	}
	return hostError(s.host.Archive(ctx, r, ref, format, w))
}

// PublicArchive streams a reachable snapshot to the caller for a public repository.
func (s *Service) PublicArchive(ctx context.Context, ws, name string, ref string, format ArchiveFormat, w io.Writer) error {
	r, err := s.publicRepo(ctx, ws, name)
	if err != nil {
		return err
	}
	return hostError(s.host.Archive(ctx, r, ref, format, w))
}
