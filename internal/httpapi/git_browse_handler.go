package httpapi

import (
	"context"
	"io"
	"net/http"
	"strings"

	"solomast/internal/delivery"
	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/apperr"
)

const publicGitPrefix = "/api/v1/public/repositories/"

type gitDownloadKey struct{}

type gitDownload struct {
	w                http.ResponseWriter
	format           delivery.ArchiveFormat
	started, aborted bool
}

func withGitBrowseResponse(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Binding errors precede strict authentication and must not be cached either.
		public := strings.HasPrefix(r.URL.Path, publicGitPrefix)
		download := r.Method == http.MethodGet && (strings.HasSuffix(r.URL.Path, "/archives") || strings.HasSuffix(r.URL.Path, "/export")) &&
			(public || strings.HasPrefix(r.URL.Path, "/api/v1/workspaces/") && strings.Contains(r.URL.Path, "/repositories/"))
		if download || public {
			w.Header().Set("Cache-Control", "no-store")
		}
		if !download {
			next.ServeHTTP(w, r)
			return
		}
		stream := &gitDownload{w: w}
		ctx := context.WithValue(r.Context(), gitDownloadKey{}, stream)
		next.ServeHTTP(w, r.WithContext(ctx))
		if stream.aborted {
			// Only net/http may handle this sentinel. Panel panic recovery would append JSON.
			panic(http.ErrAbortHandler)
		}
	})
}

func (d *gitDownload) Write(p []byte) (int, error) {
	// Delay attachment headers so early Git errors remain ordinary JSON responses.
	if !d.started {
		d.started = true
		h := d.w.Header()
		contentType := "application/zip"
		if d.format == delivery.ArchiveTarGz {
			contentType = "application/gzip"
		}
		h.Set("Content-Type", contentType)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Disposition", `attachment; filename="source.`+string(d.format)+`"`)
	}
	return d.w.Write(p)
}

func streamGitArchive(ctx context.Context, format generated.GitArchiveFormat, send func(io.Writer) error) error {
	stream, ok := ctx.Value(gitDownloadKey{}).(*gitDownload)
	if !ok {
		return delivery.Offline(nil)
	}
	stream.format = delivery.ArchiveFormat(format)
	if err := send(stream); err != nil {
		if !stream.started {
			return err
		}
		stream.aborted = true
	}
	return nil
}

// GetGitArchive streams an owner-authorized download through the strict session gate.
func (h *apiHandler) GetGitArchive(ctx context.Context, req generated.GetGitArchiveRequestObject) (generated.GetGitArchiveResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	p := req.Params
	if !p.Format.Valid() {
		return nil, invalidGitQuery()
	}
	return nil, streamGitArchive(ctx, p.Format, func(w io.Writer) error {
		return h.git.Archive(ctx, a, req.RepositoryId, derefString(p.Ref), delivery.ArchiveFormat(p.Format), w)
	})
}

// GetPublicGitArchive rechecks public access for each download, even for a known OID.
func (h *apiHandler) GetPublicGitArchive(ctx context.Context, req generated.GetPublicGitArchiveRequestObject) (generated.GetPublicGitArchiveResponseObject, error) {
	if h.git == nil {
		return nil, delivery.Offline(nil)
	}
	p := req.Params
	if !p.Format.Valid() {
		return nil, h.invalidPublicGitQuery(ctx, req.WorkspaceId, req.Name)
	}
	return nil, streamGitArchive(ctx, p.Format, func(w io.Writer) error {
		return h.git.PublicArchive(ctx, req.WorkspaceId, req.Name, derefString(p.Ref), delivery.ArchiveFormat(p.Format), w)
	})
}

// GetPublicGitRepository returns only the anonymous display fields.
func (h *apiHandler) GetPublicGitRepository(ctx context.Context, req generated.GetPublicGitRepositoryRequestObject) (generated.GetPublicGitRepositoryResponseObject, error) {
	if h.git == nil {
		return nil, delivery.Offline(nil)
	}
	r, err := h.git.PublicRepository(ctx, req.WorkspaceId, req.Name)
	if err != nil {
		return nil, err
	}
	topics := r.Topics
	if topics == nil {
		topics = []string{}
	}
	return generated.GetPublicGitRepository200JSONResponse{Body: generated.PublicGitRepository{
		Id: r.ID, WorkspaceId: r.WorkspaceID, Name: r.Name, Description: r.Description, Homepage: r.Homepage,
		Topics: topics, StarCount: r.StarCount, ForkCount: r.ForkCount, DefaultBranch: r.DefaultBranch,
		ClonePath: r.ClonePath, Archived: r.Archived, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}}, nil
}

func gitBranchesDTO(list []delivery.BranchInfo) generated.GitBranchList {
	items := make([]generated.GitBranch, len(list))
	for i, b := range list {
		items[i] = generated.GitBranch{Name: b.Name, Oid: b.OID, IsDefault: b.IsDefault, Ahead: b.Ahead, Behind: b.Behind, CommittedAt: b.CommittedAt, Subject: b.Subject}
	}
	return generated.GitBranchList{Items: items}
}

func gitTagsDTO(list []delivery.TagInfo) generated.GitTagList {
	items := make([]generated.GitTag, len(list))
	for i, t := range list {
		items[i] = generated.GitTag{Name: t.Name, Oid: t.OID, TargetOid: t.TargetOID, Annotated: t.Annotated, Tagger: t.Tagger, TaggedAt: t.TaggedAt, Message: t.Message}
	}
	return generated.GitTagList{Items: items}
}

func gitTreeDTO(t delivery.TreeListing) generated.GitTree {
	entries := make([]generated.GitTreeEntry, len(t.Entries))
	for i, e := range t.Entries {
		entries[i] = generated.GitTreeEntry{Mode: e.Mode, Name: e.Name, Path: e.Path, Type: e.Type, Oid: e.OID, Size: e.Size}
	}
	return generated.GitTree{CommitOid: t.CommitOID, Path: t.Path, Entries: entries}
}

func gitBlobDTO(b delivery.BlobContent) generated.GitBlob {
	return generated.GitBlob{Binary: b.Binary, CommitOid: b.CommitOID, Content: b.Content, Oid: b.OID, Path: b.Path, Size: b.Size, Truncated: b.Truncated}
}

func gitCommitDTO(c delivery.CommitInfo) generated.GitCommit {
	person := func(p delivery.CommitPerson) generated.GitCommitPerson {
		return generated.GitCommitPerson{Name: p.Name, Email: p.Email, When: p.When}
	}
	return generated.GitCommit{Oid: c.OID, Parents: c.Parents, Author: person(c.Author), Committer: person(c.Committer), Subject: c.Subject, Body: c.Body}
}

func gitCommitsDTO(p delivery.CommitPage) generated.GitCommitPage {
	items := make([]generated.GitCommit, len(p.Items))
	for i, c := range p.Items {
		items[i] = gitCommitDTO(c)
	}
	return generated.GitCommitPage{CommitOid: p.CommitOID, Items: items, NextCursor: p.NextCursor}
}

func gitDiffFiles(list []delivery.DiffFileStat) []generated.GitDiffFile {
	files := make([]generated.GitDiffFile, len(list))
	for i, f := range list {
		files[i] = generated.GitDiffFile{Path: f.Path, OldPath: f.OldPath, Status: f.Status, Binary: f.Binary, Additions: f.Additions, Deletions: f.Deletions}
	}
	return files
}

func gitCommitDetailDTO(d delivery.CommitDetail) generated.GitCommitDetail {
	return generated.GitCommitDetail{Commit: gitCommitDTO(d.Commit), Files: gitDiffFiles(d.Files), Patch: d.Patch, Truncated: d.Truncated}
}

func gitCompareDTO(d delivery.CompareResult) generated.GitComparison {
	return generated.GitComparison{BaseOid: d.BaseOID, HeadOid: d.HeadOID, MergeBaseOid: d.MergeBaseOID, ThreeDot: d.ThreeDot,
		Files: gitDiffFiles(d.Files), Patch: d.Patch, Truncated: d.Truncated}
}

func gitSearchDTO(r delivery.SearchResult) generated.GitSearchResult {
	matches := make([]generated.GitSearchMatch, len(r.Matches))
	for i, m := range r.Matches {
		matches[i] = generated.GitSearchMatch{Line: m.Line, Path: m.Path, Text: m.Text}
	}
	return generated.GitSearchResult{CommitOid: r.CommitOID, Query: r.Query, Matches: matches, Truncated: r.Truncated, SkippedBinary: r.SkippedBinary}
}

func gitBlameDTO(r delivery.BlameResult) generated.GitBlame {
	lines := make([]generated.GitBlameLine, len(r.Lines))
	for i, l := range r.Lines {
		lines[i] = generated.GitBlameLine{Line: l.Line, OrigLine: l.OrigLine, CommitOid: l.CommitOID, AuthorName: l.AuthorName,
			AuthorEmail: l.AuthorEmail, AuthorTime: l.AuthorTime, Summary: l.Summary, Text: l.Text}
	}
	return generated.GitBlame{CommitOid: r.CommitOID, Path: r.Path, Lines: lines}
}

func optionalString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func gitInsightsDTO(r delivery.RepositoryInsights) generated.GitRepositoryInsights {
	langs := make([]generated.GitLanguageStat, len(r.Languages))
	for i, l := range r.Languages {
		langs[i] = generated.GitLanguageStat{
			Name: l.Name, Color: l.Color, Bytes: l.Bytes, Percentage: l.Percentage,
		}
	}
	contributors := make([]generated.GitContributorStat, len(r.Contributors))
	for i, c := range r.Contributors {
		contributors[i] = generated.GitContributorStat{Name: c.Name, Commits: c.Commits}
	}
	return generated.GitRepositoryInsights{
		CommitOid:         r.CommitOID,
		CommitCount:       r.CommitCount,
		CommitCountCapped: r.CommitCountCapped,
		Languages:         langs,
		Contributors:      contributors,
		ContributorCount:  r.ContributorCount,
		Community: generated.GitCommunityProfile{
			ReadmePath:        optionalString(r.Community.ReadmePath),
			LicensePath:       optionalString(r.Community.LicensePath),
			LicenseName:       optionalString(r.Community.LicenseName),
			ContributingPath:  optionalString(r.Community.ContributingPath),
			SecurityPath:      optionalString(r.Community.SecurityPath),
			CodeOfConductPath: optionalString(r.Community.CodeOfConductPath),
		},
	}
}

func gitLogOptions(p generated.ListGitCommitsParams) delivery.CommitLogOptions {
	return delivery.CommitLogOptions{Path: derefString(p.Path), Author: derefString(p.Author), Cursor: derefString(p.Cursor), Limit: derefInt(p.Limit)}
}

func gitSearchOptions(p generated.SearchGitCodeParams) delivery.SearchOptions {
	return delivery.SearchOptions{Query: p.Q, PathPrefix: derefString(p.Path), IgnoreCase: derefBool(p.IgnoreCase), Limit: derefInt(p.Limit)}
}

func gitCompareOptions(p generated.CompareGitRefsParams) delivery.CompareOptions {
	return delivery.CompareOptions{Base: p.Base, Head: p.Head, ThreeDot: p.Mode != nil && *p.Mode == generated.ThreeDot, Path: derefString(p.Path)}
}

func (h *apiHandler) invalidPublicGitQuery(ctx context.Context, ws, name string) error {
	// Invalid parameters can short-circuit before the normal visibility check.
	if h.git == nil {
		return delivery.Offline(nil)
	}
	if _, err := h.git.PublicRepository(ctx, ws, name); err != nil {
		return err
	}
	return invalidGitQuery()
}

func invalidGitQuery() error {
	return apperr.InvalidArgument("INVALID_GIT_REQUEST", "Invalid Git request.")
}

// ListGitBranches lists branch tips and their divergence.
func (h *apiHandler) ListGitBranches(ctx context.Context, req generated.ListGitBranchesRequestObject) (generated.ListGitBranchesResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}

	result, err := h.git.Branches(ctx, a, req.RepositoryId)
	if err != nil {
		return nil, err
	}
	return generated.ListGitBranches200JSONResponse(gitBranchesDTO(result)), nil
}

// ListPublicGitBranches lists branch tips and their divergence without a session.
func (h *apiHandler) ListPublicGitBranches(ctx context.Context, req generated.ListPublicGitBranchesRequestObject) (generated.ListPublicGitBranchesResponseObject, error) {
	if h.git == nil {
		return nil, delivery.Offline(nil)
	}

	result, err := h.git.PublicBranches(ctx, req.WorkspaceId, req.Name)
	if err != nil {
		return nil, err
	}
	return generated.ListPublicGitBranches200JSONResponse{Body: gitBranchesDTO(result)}, nil
}

// ListGitTags lists tags with annotation and target details.
func (h *apiHandler) ListGitTags(ctx context.Context, req generated.ListGitTagsRequestObject) (generated.ListGitTagsResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}

	result, err := h.git.Tags(ctx, a, req.RepositoryId)
	if err != nil {
		return nil, err
	}
	return generated.ListGitTags200JSONResponse(gitTagsDTO(result)), nil
}

// ListPublicGitTags lists tags with annotation and target details without a session.
func (h *apiHandler) ListPublicGitTags(ctx context.Context, req generated.ListPublicGitTagsRequestObject) (generated.ListPublicGitTagsResponseObject, error) {
	if h.git == nil {
		return nil, delivery.Offline(nil)
	}

	result, err := h.git.PublicTags(ctx, req.WorkspaceId, req.Name)
	if err != nil {
		return nil, err
	}
	return generated.ListPublicGitTags200JSONResponse{Body: gitTagsDTO(result)}, nil
}

// GetGitTree lists a directory at a visible revision.
func (h *apiHandler) GetGitTree(ctx context.Context, req generated.GetGitTreeRequestObject) (generated.GetGitTreeResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	p := req.Params

	result, err := h.git.Tree(ctx, a, req.RepositoryId, derefString(p.Ref), derefString(p.Path))
	if err != nil {
		return nil, err
	}
	return generated.GetGitTree200JSONResponse(gitTreeDTO(result)), nil
}

// GetPublicGitTree lists a directory at a visible revision without a session.
func (h *apiHandler) GetPublicGitTree(ctx context.Context, req generated.GetPublicGitTreeRequestObject) (generated.GetPublicGitTreeResponseObject, error) {
	if h.git == nil {
		return nil, delivery.Offline(nil)
	}
	p := req.Params

	result, err := h.git.PublicTree(ctx, req.WorkspaceId, req.Name, derefString(p.Ref), derefString(p.Path))
	if err != nil {
		return nil, err
	}
	return generated.GetPublicGitTree200JSONResponse{Body: gitTreeDTO(result)}, nil
}

// GetGitBlob reads a bounded file preview.
func (h *apiHandler) GetGitBlob(ctx context.Context, req generated.GetGitBlobRequestObject) (generated.GetGitBlobResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	p := req.Params
	var maxBytes int64
	if p.MaxBytes != nil {
		maxBytes = *p.MaxBytes
		if maxBytes <= 0 {
			return nil, invalidGitQuery()
		}
	}
	result, err := h.git.Blob(ctx, a, req.RepositoryId, derefString(p.Ref), p.Path, maxBytes)
	if err != nil {
		return nil, err
	}
	return generated.GetGitBlob200JSONResponse(gitBlobDTO(result)), nil
}

// GetPublicGitBlob reads a bounded file preview without a session.
func (h *apiHandler) GetPublicGitBlob(ctx context.Context, req generated.GetPublicGitBlobRequestObject) (generated.GetPublicGitBlobResponseObject, error) {
	if h.git == nil {
		return nil, delivery.Offline(nil)
	}
	p := req.Params
	var maxBytes int64
	if p.MaxBytes != nil {
		maxBytes = *p.MaxBytes
		if maxBytes <= 0 {
			return nil, h.invalidPublicGitQuery(ctx, req.WorkspaceId, req.Name)
		}
	}
	result, err := h.git.PublicBlob(ctx, req.WorkspaceId, req.Name, derefString(p.Ref), p.Path, maxBytes)
	if err != nil {
		return nil, err
	}
	return generated.GetPublicGitBlob200JSONResponse{Body: gitBlobDTO(result)}, nil
}

// ListGitCommits pages through history from a pinned tip.
func (h *apiHandler) ListGitCommits(ctx context.Context, req generated.ListGitCommitsRequestObject) (generated.ListGitCommitsResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	p := req.Params
	if p.Limit != nil && *p.Limit <= 0 {
		return nil, invalidGitQuery()
	}
	result, err := h.git.Commits(ctx, a, req.RepositoryId, derefString(p.Ref), gitLogOptions(p))
	if err != nil {
		return nil, err
	}
	return generated.ListGitCommits200JSONResponse(gitCommitsDTO(result)), nil
}

// ListPublicGitCommits pages through history from a pinned tip without a session.
func (h *apiHandler) ListPublicGitCommits(ctx context.Context, req generated.ListPublicGitCommitsRequestObject) (generated.ListPublicGitCommitsResponseObject, error) {
	if h.git == nil {
		return nil, delivery.Offline(nil)
	}
	p := generated.ListGitCommitsParams(req.Params)
	if p.Limit != nil && *p.Limit <= 0 {
		return nil, h.invalidPublicGitQuery(ctx, req.WorkspaceId, req.Name)
	}
	result, err := h.git.PublicCommits(ctx, req.WorkspaceId, req.Name, derefString(p.Ref), gitLogOptions(p))
	if err != nil {
		return nil, err
	}
	return generated.ListPublicGitCommits200JSONResponse{Body: gitCommitsDTO(result)}, nil
}

// GetGitCommit reads a commit and its first-parent changes.
func (h *apiHandler) GetGitCommit(ctx context.Context, req generated.GetGitCommitRequestObject) (generated.GetGitCommitResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}

	result, err := h.git.CommitDetail(ctx, a, req.RepositoryId, req.Ref)
	if err != nil {
		return nil, err
	}
	return generated.GetGitCommit200JSONResponse(gitCommitDetailDTO(result)), nil
}

// GetPublicGitCommit reads a commit and its first-parent changes without a session.
func (h *apiHandler) GetPublicGitCommit(ctx context.Context, req generated.GetPublicGitCommitRequestObject) (generated.GetPublicGitCommitResponseObject, error) {
	if h.git == nil {
		return nil, delivery.Offline(nil)
	}

	result, err := h.git.PublicCommitDetail(ctx, req.WorkspaceId, req.Name, req.Ref)
	if err != nil {
		return nil, err
	}
	return generated.GetPublicGitCommit200JSONResponse{Body: gitCommitDetailDTO(result)}, nil
}

// CompareGitRefs compares snapshots or changes since their merge base.
func (h *apiHandler) CompareGitRefs(ctx context.Context, req generated.CompareGitRefsRequestObject) (generated.CompareGitRefsResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	p := req.Params
	if p.Mode != nil && !p.Mode.Valid() {
		return nil, invalidGitQuery()
	}
	result, err := h.git.Compare(ctx, a, req.RepositoryId, gitCompareOptions(p))
	if err != nil {
		return nil, err
	}
	return generated.CompareGitRefs200JSONResponse(gitCompareDTO(result)), nil
}

// ComparePublicGitRefs compares snapshots or changes since their merge base without a session.
func (h *apiHandler) ComparePublicGitRefs(ctx context.Context, req generated.ComparePublicGitRefsRequestObject) (generated.ComparePublicGitRefsResponseObject, error) {
	if h.git == nil {
		return nil, delivery.Offline(nil)
	}
	p := generated.CompareGitRefsParams(req.Params)
	if p.Mode != nil && !p.Mode.Valid() {
		return nil, h.invalidPublicGitQuery(ctx, req.WorkspaceId, req.Name)
	}
	result, err := h.git.PublicCompare(ctx, req.WorkspaceId, req.Name, gitCompareOptions(p))
	if err != nil {
		return nil, err
	}
	return generated.ComparePublicGitRefs200JSONResponse{Body: gitCompareDTO(result)}, nil
}

// SearchGitCode searches a snapshot for literal text.
func (h *apiHandler) SearchGitCode(ctx context.Context, req generated.SearchGitCodeRequestObject) (generated.SearchGitCodeResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	p := req.Params
	if p.Limit != nil && *p.Limit <= 0 {
		return nil, invalidGitQuery()
	}
	result, err := h.git.Search(ctx, a, req.RepositoryId, derefString(p.Ref), gitSearchOptions(p))
	if err != nil {
		return nil, err
	}
	return generated.SearchGitCode200JSONResponse(gitSearchDTO(result)), nil
}

// SearchPublicGitCode searches a snapshot for literal text without a session.
func (h *apiHandler) SearchPublicGitCode(ctx context.Context, req generated.SearchPublicGitCodeRequestObject) (generated.SearchPublicGitCodeResponseObject, error) {
	if h.git == nil {
		return nil, delivery.Offline(nil)
	}
	p := generated.SearchGitCodeParams(req.Params)
	if p.Limit != nil && *p.Limit <= 0 {
		return nil, h.invalidPublicGitQuery(ctx, req.WorkspaceId, req.Name)
	}
	result, err := h.git.PublicSearch(ctx, req.WorkspaceId, req.Name, derefString(p.Ref), gitSearchOptions(p))
	if err != nil {
		return nil, err
	}
	return generated.SearchPublicGitCode200JSONResponse{Body: gitSearchDTO(result)}, nil
}

// GetGitBlame reads the origin of each line in a text file.
func (h *apiHandler) GetGitBlame(ctx context.Context, req generated.GetGitBlameRequestObject) (generated.GetGitBlameResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	p := req.Params

	result, err := h.git.Blame(ctx, a, req.RepositoryId, derefString(p.Ref), p.Path)
	if err != nil {
		return nil, err
	}
	return generated.GetGitBlame200JSONResponse(gitBlameDTO(result)), nil
}

// GetPublicGitBlame reads the origin of each line in a text file without a session.
func (h *apiHandler) GetPublicGitBlame(ctx context.Context, req generated.GetPublicGitBlameRequestObject) (generated.GetPublicGitBlameResponseObject, error) {
	if h.git == nil {
		return nil, delivery.Offline(nil)
	}
	p := req.Params

	result, err := h.git.PublicBlame(ctx, req.WorkspaceId, req.Name, derefString(p.Ref), p.Path)
	if err != nil {
		return nil, err
	}
	return generated.GetPublicGitBlame200JSONResponse{Body: gitBlameDTO(result)}, nil
}

// GetGitInsights aggregates languages, contributors, commit count and community files.
func (h *apiHandler) GetGitInsights(ctx context.Context, req generated.GetGitInsightsRequestObject) (generated.GetGitInsightsResponseObject, error) {
	a, err := h.gitScope(ctx, req.WorkspaceId)
	if err != nil {
		return nil, err
	}
	result, err := h.git.Insights(ctx, a, req.RepositoryId, derefString(req.Params.Ref))
	if err != nil {
		return nil, err
	}
	return generated.GetGitInsights200JSONResponse(gitInsightsDTO(result)), nil
}

// GetPublicGitInsights aggregates repository insights for a public repository without a session.
func (h *apiHandler) GetPublicGitInsights(ctx context.Context, req generated.GetPublicGitInsightsRequestObject) (generated.GetPublicGitInsightsResponseObject, error) {
	if h.git == nil {
		return nil, delivery.Offline(nil)
	}
	result, err := h.git.PublicInsights(ctx, req.WorkspaceId, req.Name, derefString(req.Params.Ref))
	if err != nil {
		return nil, err
	}
	return generated.GetPublicGitInsights200JSONResponse{Body: gitInsightsDTO(result)}, nil
}
