package gitexec

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"solomast/internal/delivery"
)

var _ delivery.BrowseHosting = (*Storage)(nil)

var (
	// ErrEmptyRepository signals an unborn HEAD with no visible refs.
	ErrEmptyRepository = errors.New("empty repository")
	// ErrRefNotFound conceals private and unreachable revisions.
	ErrRefNotFound = errors.New("revision not found")
	// ErrPathNotFound indicates a missing entry in the selected snapshot.
	ErrPathNotFound = errors.New("path not found")
	// ErrNotAFile rejects trees, gitlinks and non-text blame targets.
	ErrNotAFile = errors.New("not a readable file")
	// ErrNotADirectory rejects a non-tree listing target.
	ErrNotADirectory = errors.New("not a directory")
	// ErrFileTooLarge indicates an operation that cannot return partial data.
	ErrFileTooLarge = errors.New("data exceeds the Git read limit")
	// ErrInvalidQuery rejects malformed arguments before Git interprets them.
	ErrInvalidQuery = errors.New("invalid Git query")
	// ErrNoMergeBase distinguishes disjoint histories from missing revisions.
	ErrNoMergeBase = errors.New("no common ancestor")

	errMalformed = errors.New("malformed Git output")
	hexRef       = regexp.MustCompile("^[0-9a-fA-F]{4,64}$")
)

const (
	metadataLimit = 4 << 20
	maxEntries    = 20000
	maxPatch      = 2 << 20
	maxBlame      = 1 << 20
	binaryProbe   = 8 << 10
)

type browseRepo struct {
	storage *Storage
	dir     string
}

func (s *Storage) browse(r delivery.Repository) (browseRepo, error) {
	dir, err := s.path(r)
	if err != nil {
		return browseRepo{}, err
	}
	if err = checkRepository(dir, r); err != nil {
		return browseRepo{}, err
	}
	return browseRepo{s, dir}, nil
}

func (b browseRepo) command(ctx context.Context, args ...string) *exec.Cmd {
	// Replacement objects must never substitute private history after authorization.
	base := []string{"--git-dir=" + b.dir, "--no-replace-objects", "--literal-pathspecs", "-c", "core.bigFileThreshold=8m"}
	return b.storage.command(ctx, append(base, args...)...)
}

func (b browseRepo) read(ctx context.Context, limit int64, args ...string) ([]byte, bool, error) {
	cmd := b.command(ctx, args...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, false, err
	}
	if err = cmd.Start(); err != nil {
		return nil, false, err
	}
	data, readErr := io.ReadAll(io.LimitReader(out, limit+1))
	_ = out.Close()
	truncated := int64(len(data)) > limit
	if truncated || readErr != nil {
		// Stop even a producer that keeps walking history after a broken pipe.
		_ = cmd.Process.Kill()
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return nil, false, ctx.Err()
	}
	if readErr != nil {
		return nil, false, readErr
	}
	if truncated {
		return data[:limit], true, nil
	}
	return data, false, err
}

func (b browseRepo) output(ctx context.Context, args ...string) (string, error) {
	data, over, err := b.read(ctx, metadataLimit, args...)
	if over {
		return "", ErrFileTooLarge
	}
	return string(data), err
}

func noMatch(err error) bool {
	e, ok := errors.AsType[*exec.ExitError](err)
	return ok && e.ExitCode() == 1
}

func validPath(p string) bool {
	return len(p) <= 4096 && p != "." && p != ".." && !strings.HasPrefix(p, "-") &&
		!strings.HasPrefix(p, "../") && !strings.ContainsAny(p, "\\\x00") &&
		!path.IsAbs(p) && path.Clean(p) == p && (len(p) < 3 || p[1:3] != ":/")
}

func fullOID(s string) bool {
	return (len(s) == 40 || len(s) == 64) && hexRef.MatchString(s)
}

// ResolveCommit pins a visible branch, tag or reachable abbreviation to a full commit ID.
func (s *Storage) ResolveCommit(ctx context.Context, r delivery.Repository, ref string) (string, error) {
	b, err := s.browse(r)
	if err != nil {
		return "", err
	}
	return b.resolve(ctx, ref)
}

func (b browseRepo) resolve(ctx context.Context, ref string) (string, error) {
	if len(ref) > 1024 || strings.HasPrefix(ref, "-") || strings.Contains(ref, "..") ||
		strings.Contains(ref, "@{") || strings.ContainsAny(ref, " \t\r\n\x00~^:?*[\\") {
		return "", ErrInvalidQuery
	}
	var names []string
	switch {
	case ref == "" || ref == "HEAD":
		names = []string{"HEAD"}
	case fullOID(ref):
		// A branch named after a commit must not redirect a pinned page cursor.
		names = []string{ref}
	case strings.HasPrefix(ref, "refs/heads/"), strings.HasPrefix(ref, "refs/tags/"):
		names = []string{ref}
	case strings.HasPrefix(ref, "refs/"):
		return "", ErrRefNotFound
	default:
		names = []string{"refs/heads/" + ref, "refs/tags/" + ref}
		if hexRef.MatchString(ref) {
			names = append(names, ref)
		}
	}
	for _, name := range names {
		out, err := b.output(ctx, "rev-parse", "--verify", "--quiet", "--end-of-options", name+"^{commit}")
		if noMatch(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		oid := strings.TrimSpace(out)
		if !fullOID(oid) {
			return "", errMalformed
		}
		if name == ref && hexRef.MatchString(ref) && !strings.HasPrefix(oid, strings.ToLower(ref)) {
			return "", ErrRefNotFound
		}
		// Recheck even HEAD and page cursors. A known ID or a detached HEAD grants no access.
		visible, err := b.output(ctx, "for-each-ref", "--format=%(refname)", "--contains="+oid, "--count=1", "refs/heads/", "refs/tags/")
		if err != nil {
			return "", err
		}
		if visible == "" {
			return "", ErrRefNotFound
		}
		return oid, nil
	}
	if ref == "" || ref == "HEAD" {
		refs, err := b.output(ctx, "for-each-ref", "--count=1", "refs/heads/", "refs/tags/")
		if err != nil {
			return "", err
		}
		if refs == "" {
			return "", ErrEmptyRepository
		}
	}
	return "", ErrRefNotFound
}

func gitTime(value string) time.Time {
	seconds, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(seconds, 0).UTC()
}

// Branches computes exact divergence against the same default tip for every branch.
func (s *Storage) Branches(ctx context.Context, r delivery.Repository) ([]delivery.BranchInfo, error) {
	b, err := s.browse(r)
	if err != nil {
		return nil, err
	}
	const maxBranches = 256
	out, err := b.output(ctx, "for-each-ref", "--count="+strconv.Itoa(maxBranches+1),
		"--format=%(refname:strip=2)%00%(objectname)%00%(HEAD)%00%(committerdate:unix)%00%(subject)%00", "refs/heads/")
	if err != nil {
		return nil, err
	}
	items := []delivery.BranchInfo{}
	var head string
	for record := range strings.SplitSeq(out, "\x00\n") {
		if record == "" {
			continue
		}
		if len(items) >= maxBranches {
			return nil, ErrFileTooLarge
		}
		f := strings.SplitN(record, "\x00", 5)
		if len(f) != 5 {
			return nil, errMalformed
		}
		item := delivery.BranchInfo{Name: f[0], OID: f[1], IsDefault: f[2] == "*", CommittedAt: gitTime(f[3]), Subject: f[4]}
		if item.IsDefault {
			head = item.OID
		}
		items = append(items, item)
	}
	for i, item := range items {
		if head == "" || item.OID == head {
			continue
		}
		counts, err := b.output(ctx, "rev-list", "--left-right", "--count", item.OID+"..."+head, "--")
		if err != nil {
			return nil, err
		}
		pair := strings.Fields(counts)
		if len(pair) != 2 {
			return nil, errMalformed
		}
		items[i].Ahead, err = strconv.Atoi(pair[0])
		if err != nil {
			return nil, err
		}
		items[i].Behind, err = strconv.Atoi(pair[1])
		if err != nil {
			return nil, err
		}
	}
	return items, nil
}

// Tags preserves multiline annotations without attributing commit messages to lightweight tags.
func (s *Storage) Tags(ctx context.Context, r delivery.Repository) ([]delivery.TagInfo, error) {
	b, err := s.browse(r)
	if err != nil {
		return nil, err
	}
	out, err := b.output(ctx, "for-each-ref", "--format=%(refname:strip=2)%00%(objectname)%00%(objecttype)%00%(*objectname)%00%(taggername)%00%(taggerdate:unix)%00%(if:equals=tag)%(objecttype)%(then)%(contents)%(end)%00", "refs/tags/")
	if err != nil {
		return nil, err
	}
	items := []delivery.TagInfo{}
	for record := range strings.SplitSeq(out, "\x00\n") {
		if record == "" {
			continue
		}
		if len(items) >= maxEntries {
			return nil, ErrFileTooLarge
		}
		f := strings.SplitN(record, "\x00", 7)
		if len(f) != 7 {
			return nil, errMalformed
		}
		items = append(items, delivery.TagInfo{Name: f[0], OID: f[1], TargetOID: cmp.Or(f[3], f[1]), Annotated: f[2] == "tag",
			Tagger: f[4], TaggedAt: gitTime(f[5]), Message: strings.TrimSuffix(f[6], "\n")})
	}
	return items, nil
}

func (b browseRepo) entries(ctx context.Context, oid, p string) ([]delivery.TreeEntry, error) {
	args := []string{"ls-tree", "-z", "-l", oid, "--"}
	if p != "" {
		args = append(args, p)
	}
	out, err := b.output(ctx, args...)
	if err != nil {
		return nil, err
	}
	entries := []delivery.TreeEntry{}
	for record := range strings.SplitSeq(out, "\x00") {
		if record == "" {
			continue
		}
		if len(entries) >= maxEntries {
			return nil, ErrFileTooLarge
		}
		info, name, ok := strings.Cut(record, "\t")
		fields := strings.Fields(info)
		if !ok || len(fields) != 4 {
			return nil, errMalformed
		}
		entry := delivery.TreeEntry{Name: path.Base(name), Path: name, Mode: fields[0], Type: fields[1], OID: fields[2]}
		if fields[3] != "-" {
			entry.Size, err = strconv.ParseInt(fields[3], 10, 64)
			if err != nil {
				return nil, err
			}
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func (b browseRepo) entry(ctx context.Context, oid, p string) (delivery.TreeEntry, error) {
	items, err := b.entries(ctx, oid, p)
	if err != nil {
		return delivery.TreeEntry{}, err
	}
	if len(items) != 1 || items[0].Path != p {
		return delivery.TreeEntry{}, ErrPathNotFound
	}
	return items[0], nil
}

// Tree lists direct children in directory-first order.
func (s *Storage) Tree(ctx context.Context, r delivery.Repository, ref, subPath string) (delivery.TreeListing, error) {
	var result delivery.TreeListing
	if subPath != "" && !validPath(subPath) {
		return result, ErrInvalidQuery
	}
	b, err := s.browse(r)
	if err != nil {
		return result, err
	}
	oid, err := b.resolve(ctx, ref)
	if err != nil {
		return result, err
	}
	result.CommitOID, result.Path = oid, subPath
	if subPath != "" {
		entry, err := b.entry(ctx, oid, subPath)
		if err != nil {
			return result, err
		}
		if entry.Type != "tree" {
			return result, ErrNotADirectory
		}
		subPath += "/"
	}
	result.Entries, err = b.entries(ctx, oid, subPath)
	slices.SortFunc(result.Entries, func(a, b delivery.TreeEntry) int {
		if (a.Type == "tree") != (b.Type == "tree") {
			if a.Type == "tree" {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return result, err
}

// Blob probes the binary prefix even when the requested text preview is shorter.
func (s *Storage) Blob(ctx context.Context, r delivery.Repository, ref, filePath string, maxBytes int64) (delivery.BlobContent, error) {
	b, err := s.browse(r)
	if err != nil {
		return delivery.BlobContent{}, err
	}
	return b.blob(ctx, ref, filePath, maxBytes)
}

func (b browseRepo) blob(ctx context.Context, ref, filePath string, maxBytes int64) (delivery.BlobContent, error) {
	var result delivery.BlobContent
	if !validPath(filePath) || maxBytes < 0 {
		return result, ErrInvalidQuery
	}
	oid, err := b.resolve(ctx, ref)
	if err != nil {
		return result, err
	}
	entry, err := b.entry(ctx, oid, filePath)
	if err != nil {
		return result, err
	}
	if entry.Type != "blob" {
		return result, ErrNotAFile
	}
	maxBytes = min(cmp.Or(maxBytes, 1<<20), 4<<20)
	data, _, err := b.read(ctx, max(maxBytes, binaryProbe), "cat-file", "blob", entry.OID)
	if err != nil {
		return result, err
	}
	result = delivery.BlobContent{CommitOID: oid, Path: filePath, OID: entry.OID, Size: entry.Size,
		Binary: bytes.IndexByte(data[:min(len(data), binaryProbe)], 0) >= 0, Truncated: entry.Size > maxBytes}
	if !result.Binary {
		result.Content = string(data[:min(int64(len(data)), maxBytes)])
	}
	return result, nil
}

const logFormat = "--format=%H%x00%P%x00%an%x00%ae%x00%at%x00%cn%x00%ce%x00%ct%x00%s%x00%b"

func (b browseRepo) history(ctx context.Context, oid string, opts delivery.CommitLogOptions, skip, count int) ([]delivery.CommitInfo, error) {
	args := []string{"log", "-z", logFormat, "--max-count=" + strconv.Itoa(count), "--skip=" + strconv.Itoa(skip)}
	if opts.Author != "" {
		args = append(args, "--fixed-strings", "--author="+opts.Author)
	}
	args = append(args, oid, "--")
	if opts.Path != "" {
		args = append(args, opts.Path)
	}
	out, err := b.output(ctx, args...)
	if err != nil {
		return nil, err
	}
	items := []delivery.CommitInfo{}
	for out != "" {
		var f [10]string
		for i := range f {
			var ok bool
			f[i], out, ok = strings.Cut(out, "\x00")
			if !ok {
				return nil, errMalformed
			}
		}
		if !fullOID(f[0]) || len(items) >= count {
			return nil, errMalformed
		}
		items = append(items, delivery.CommitInfo{OID: f[0], Parents: strings.Fields(f[1]),
			Author:    delivery.CommitPerson{Name: f[2], Email: f[3], When: gitTime(f[4])},
			Committer: delivery.CommitPerson{Name: f[5], Email: f[6], When: gitTime(f[7])},
			Subject:   f[8], Body: strings.TrimSuffix(f[9], "\n")})
	}
	return items, nil
}

// Commits resumes from a pinned tip and offset so merge siblings survive page boundaries.
func (s *Storage) Commits(ctx context.Context, r delivery.Repository, ref string, opts delivery.CommitLogOptions) (delivery.CommitPage, error) {
	var page delivery.CommitPage
	if opts.Path != "" && !validPath(opts.Path) || opts.Limit < 0 || opts.Limit > 100 || len(opts.Author) > 512 || strings.ContainsAny(opts.Author, "\x00\r\n") {
		return page, ErrInvalidQuery
	}
	limit := cmp.Or(opts.Limit, 30)
	skip := 0
	if opts.Cursor != "" {
		tip, offset, ok := strings.Cut(opts.Cursor, ":")
		n, err := strconv.Atoi(offset)
		if !ok || !fullOID(tip) || err != nil || n < 1 || n > 10000000 {
			return page, ErrInvalidQuery
		}
		ref, skip = tip, n
	}
	b, err := s.browse(r)
	if err != nil {
		return page, err
	}
	oid, err := b.resolve(ctx, ref)
	if err != nil {
		return page, err
	}
	items, err := b.history(ctx, oid, opts, skip, limit+1)
	if err != nil {
		return page, err
	}
	if len(items) > limit {
		page.NextCursor = oid + ":" + strconv.Itoa(skip+limit)
		items = items[:limit]
	}
	page.CommitOID, page.Items = oid, items
	return page, nil
}

func parseStats(out string) ([]delivery.DiffFileStat, error) {
	// Raw records and numstat records share diff queue order. Summary text quotes
	// paths and cannot unambiguously represent tabs, newlines or rename arrows.
	next := func() string {
		var field string
		field, out, _ = strings.Cut(out, "\x00")
		return field
	}
	files := []delivery.DiffFileStat{}
	for strings.HasPrefix(out, ":") {
		if len(files) >= maxEntries {
			return nil, ErrFileTooLarge
		}
		header := strings.Fields(next())
		if len(header) != 5 {
			return nil, errMalformed
		}
		f := delivery.DiffFileStat{Path: next()}
		switch header[4][0] {
		case 'A':
			f.Status = "added"
		case 'M':
			f.Status = "modified"
		case 'D':
			f.Status = "deleted"
		case 'R', 'C':
			f.Status = "renamed"
			if header[4][0] == 'C' {
				f.Status = "copied"
			}
			f.OldPath, f.Path = f.Path, next()
		case 'T':
			f.Status = "type_changed"
		default:
			return nil, errMalformed
		}
		files = append(files, f)
	}
	for i := range files {
		f := &files[i]
		fields := strings.SplitN(next(), "\t", 3)
		if len(fields) != 3 {
			return nil, errMalformed
		}
		name := fields[2]
		if name == "" {
			if next() != f.OldPath {
				return nil, errMalformed
			}
			name = next()
		}
		if name != f.Path {
			return nil, errMalformed
		}
		if fields[0] == "-" && fields[1] == "-" {
			f.Binary = true
			continue
		}
		var err error
		f.Additions, err = strconv.Atoi(fields[0])
		if err != nil {
			return nil, err
		}
		f.Deletions, err = strconv.Atoi(fields[1])
		if err != nil {
			return nil, err
		}
	}
	if out != "" {
		return nil, errMalformed
	}
	return files, nil
}

func (b browseRepo) diff(ctx context.Context, base, head, p string) (delivery.CompareResult, error) {
	var result delivery.CompareResult
	args := []string{"diff", "--no-ext-diff", "--no-textconv", "-M", "-C", "-l1000"}
	if base == "" {
		args[0] = "diff-tree"
		args = append(args, "--root", "-r", "--no-commit-id")
	} else {
		args = append(args, base)
	}
	out, err := b.output(ctx, append(args, "--raw", "--numstat", "-z", head, "--")...)
	if err != nil {
		return result, err
	}
	result.Files, err = parseStats(out)
	if err != nil {
		return result, err
	}
	args = append(args, "-p", "--no-color", head, "--")
	if p != "" {
		i := slices.IndexFunc(result.Files, func(f delivery.DiffFileStat) bool { return f.Path == p || f.OldPath == p })
		if i < 0 {
			return result, ErrPathNotFound
		}
		f := result.Files[i]
		if f.Status == "renamed" {
			args = append(args, f.OldPath)
		}
		args = append(args, f.Path)
	}
	patch, over, err := b.read(ctx, maxPatch, args...)
	result.Patch, result.Truncated = string(patch), over
	return result, err
}

// CommitDetail includes the root commit's additions and first-parent merge changes.
func (s *Storage) CommitDetail(ctx context.Context, r delivery.Repository, ref string) (delivery.CommitDetail, error) {
	var detail delivery.CommitDetail
	b, err := s.browse(r)
	if err != nil {
		return detail, err
	}
	oid, err := b.resolve(ctx, ref)
	if err != nil {
		return detail, err
	}
	items, err := b.history(ctx, oid, delivery.CommitLogOptions{}, 0, 1)
	if err != nil {
		return detail, err
	}
	if len(items) != 1 {
		return detail, errMalformed
	}
	detail.Commit = items[0]
	var base string
	if len(detail.Commit.Parents) > 0 {
		base = detail.Commit.Parents[0]
	}
	diff, err := b.diff(ctx, base, oid, "")
	detail.Files, detail.Patch, detail.Truncated = diff.Files, diff.Patch, diff.Truncated
	return detail, err
}

// Compare uses a common ancestor only for three-dot patch and file generation.
func (s *Storage) Compare(ctx context.Context, r delivery.Repository, opts delivery.CompareOptions) (delivery.CompareResult, error) {
	var result delivery.CompareResult
	if opts.Base == "" || opts.Head == "" || opts.Path != "" && !validPath(opts.Path) {
		return result, ErrInvalidQuery
	}
	b, err := s.browse(r)
	if err != nil {
		return result, err
	}
	base, err := b.resolve(ctx, opts.Base)
	if err != nil {
		return result, err
	}
	head, err := b.resolve(ctx, opts.Head)
	if err != nil {
		return result, err
	}
	ancestor, err := b.output(ctx, "merge-base", base, head)
	if noMatch(err) {
		if opts.ThreeDot {
			return result, ErrNoMergeBase
		}
	} else if err != nil {
		return result, err
	}
	ancestor = strings.TrimSpace(ancestor)
	from := base
	if opts.ThreeDot {
		from = ancestor
	}
	result, err = b.diff(ctx, from, head, opts.Path)
	result.BaseOID, result.HeadOID, result.MergeBaseOID, result.ThreeDot = base, head, ancestor, opts.ThreeDot
	return result, err
}

// Search excludes binary blobs and treats a successful empty search as an empty list.
func (s *Storage) Search(ctx context.Context, r delivery.Repository, ref string, opts delivery.SearchOptions) (delivery.SearchResult, error) {
	var result delivery.SearchResult
	if opts.Query == "" || len(opts.Query) > 4096 || strings.ContainsAny(opts.Query, "\r\n\x00") || opts.Limit < 0 || opts.Limit > 500 ||
		opts.PathPrefix != "" && !validPath(opts.PathPrefix) {
		return result, ErrInvalidQuery
	}
	b, err := s.browse(r)
	if err != nil {
		return result, err
	}
	oid, err := b.resolve(ctx, ref)
	if err != nil {
		return result, err
	}
	args := []string{"grep", "--threads=1", "--no-color", "-n", "-F", "-I", "-z"}
	if opts.IgnoreCase {
		args = append(args, "-i")
	}
	args = append(args, "-e", opts.Query, oid, "--")
	if opts.PathPrefix != "" {
		args = append(args, opts.PathPrefix)
	}
	data, over, err := b.read(ctx, metadataLimit, args...)
	if err != nil && !noMatch(err) {
		return result, err
	}
	result = delivery.SearchResult{CommitOID: oid, Query: opts.Query, SkippedBinary: true, Truncated: over, Matches: []delivery.SearchMatch{}}
	out := string(data)
	for out != "" {
		if len(result.Matches) >= cmp.Or(opts.Limit, 100) {
			result.Truncated = true
			break
		}
		name, rest, hasPath := strings.Cut(out, "\x00")
		number, rest, hasLine := strings.Cut(rest, "\x00")
		line, tail, complete := strings.Cut(rest, "\n")
		if !hasPath || !hasLine || !complete {
			if over {
				break
			}
			return result, errMalformed
		}
		n, err := strconv.Atoi(number)
		if err != nil || !strings.HasPrefix(name, oid+":") {
			return result, errMalformed
		}
		result.Matches = append(result.Matches, delivery.SearchMatch{Path: strings.TrimPrefix(name, oid+":"), Line: n, Text: line})
		out = tail
	}
	return result, nil
}

// Blame limits both input size and porcelain expansion for files with many short lines.
func (s *Storage) Blame(ctx context.Context, r delivery.Repository, ref, filePath string) (delivery.BlameResult, error) {
	var result delivery.BlameResult
	b, err := s.browse(r)
	if err != nil {
		return result, err
	}
	blob, err := b.blob(ctx, ref, filePath, binaryProbe)
	if err != nil {
		return result, err
	}
	if blob.Size > maxBlame {
		return result, ErrFileTooLarge
	}
	if blob.Binary {
		return result, ErrNotAFile
	}
	data, over, err := b.read(ctx, 8<<20, "blame", "--line-porcelain", "--no-textconv", blob.CommitOID, "--", filePath)
	if err != nil {
		return result, err
	}
	if over {
		return result, ErrFileTooLarge
	}
	result = delivery.BlameResult{CommitOID: blob.CommitOID, Path: filePath, Lines: []delivery.BlameLine{}}
	var line delivery.BlameLine
	for raw := range strings.Lines(string(data)) {
		field := strings.TrimSuffix(raw, "\n")
		if line.CommitOID == "" {
			header := strings.Fields(field)
			if len(header) < 3 || !fullOID(header[0]) {
				return result, errMalformed
			}
			line.CommitOID = header[0]
			line.OrigLine, err = strconv.Atoi(header[1])
			if err != nil {
				return result, err
			}
			line.Line, err = strconv.Atoi(header[2])
			if err != nil {
				return result, err
			}
			continue
		}
		if strings.HasPrefix(field, "\t") {
			if len(result.Lines) >= maxEntries {
				return delivery.BlameResult{}, ErrFileTooLarge
			}
			line.Text = field[1:]
			result.Lines = append(result.Lines, line)
			line = delivery.BlameLine{}
			continue
		}
		key, value, _ := strings.Cut(field, " ")
		switch key {
		case "author":
			line.AuthorName = value
		case "author-mail":
			line.AuthorEmail = strings.TrimSuffix(strings.TrimPrefix(value, "<"), ">")
		case "author-time":
			line.AuthorTime = gitTime(value)
		case "summary":
			line.Summary = value
		}
	}
	if line.CommitOID != "" {
		return result, errMalformed
	}
	return result, nil
}

// Archive streams a pinned snapshot under a safe repository-specific directory.
func (s *Storage) Archive(ctx context.Context, r delivery.Repository, ref string, format delivery.ArchiveFormat, w io.Writer) error {
	if !delivery.ValidName(r.Name) || format != delivery.ArchiveZIP && format != delivery.ArchiveTarGz || w == nil {
		return ErrInvalidQuery
	}
	b, err := s.browse(r)
	if err != nil {
		return err
	}
	oid, err := b.resolve(ctx, ref)
	if err != nil {
		return err
	}
	cmd := b.command(ctx, "archive", "--format="+string(format), "--prefix="+r.Name+"-"+oid[:12]+"/", oid, "--")
	cmd.Stdout = w
	return cmd.Run()
}
