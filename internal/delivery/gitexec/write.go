package gitexec

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"solomast/internal/delivery"
)

var (
	// ErrRefChanged invalidates a write based on a stale ref or blob.
	ErrRefChanged = errors.New("reference changed")
	// ErrRefExists prevents creation from replacing an existing ref.
	ErrRefExists = errors.New("reference already exists")
	// ErrProtectedDefaultBranch protects both the recorded default and the live HEAD.
	ErrProtectedDefaultBranch = errors.New("cannot delete the default branch")
	// ErrMergeConflict identifies an unresolved three-way merge.
	ErrMergeConflict = errors.New("merge conflict")
	// ErrEmptyCommit prevents publishing a change with no effect.
	ErrEmptyCommit = errors.New("empty Git commit")
	// ErrPathExists protects existing files and directory boundaries.
	ErrPathExists = errors.New("path already exists")
)

// ConflictError carries exact repository paths without exposing Git diagnostics.
type ConflictError struct{ Files []string }

// Error keeps repository content out of the public error message.
func (*ConflictError) Error() string { return ErrMergeConflict.Error() }

// Unwrap lets callers classify conflicts without parsing file names.
func (*ConflictError) Unwrap() error { return ErrMergeConflict }

func validOID(oid string) bool {
	return fullOID(oid) && strings.Trim(oid, "0") != ""
}

// Only fixed-output plumbing commands use this path. Larger reads use browseRepo.output.
func (b browseRepo) write(ctx context.Context, input io.Reader, env []string, args ...string) (string, error) {
	// Server-authorized writes have no receive-pack socket for the transport hooks.
	cmd := b.command(ctx, append([]string{"-c", "core.hooksPath=/dev/null"}, args...)...)
	cmd.Stdin = input
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.Output()
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return strings.TrimSpace(string(out)), nil
}

type refGuard struct {
	name, expected string
}

func (b browseRepo) changeRef(ctx context.Context, change delivery.Change, guard refGuard) error {
	// A guard must participate in the same prepare as the write. A prior read
	// alone cannot prevent a new push between review and publication.
	var tx strings.Builder
	tx.WriteString("start\n")
	switch guard.name {
	case "":
	case "HEAD":
		if !validRemoteRef(guard.expected) || !strings.HasPrefix(guard.expected, heads) {
			return ErrInvalidQuery
		}
		fmt.Fprintf(&tx, "symref-verify HEAD %s\n", guard.expected)
	default:
		if !validRemoteRef(guard.name) || !validOID(guard.expected) {
			return ErrInvalidQuery
		}
		fmt.Fprintf(&tx, "verify %s %s\n", guard.name, guard.expected)
	}
	if !validRemoteRef(change.Ref) || change.Old != "" && !fullOID(change.Old) ||
		change.New != "" && !validOID(change.New) || change.Old == "" && change.New == "" {
		return ErrInvalidQuery
	}
	switch {
	case change.Old == "":
		fmt.Fprintf(&tx, "create %s %s\n", change.Ref, change.New)
	case change.New == "":
		// update-ref accepts a 40-digit abbreviation in SHA-256 repositories.
		// Compare the unpeeled ID in full before asking Git to lock that value.
		oid, err := b.output(ctx, "rev-parse", "--verify", "--quiet", "--end-of-options", change.Ref)
		if noMatch(err) || err == nil && !strings.EqualFold(strings.TrimSpace(oid), change.Old) {
			return ErrRefChanged
		}
		if err != nil {
			return err
		}
		fmt.Fprintf(&tx, "delete %s %s\n", change.Ref, change.Old)
	default:
		fmt.Fprintf(&tx, "update %s %s %s\n", change.Ref, change.New, change.Old)
	}
	tx.WriteString("prepare\ncommit\n")
	_, err := b.write(ctx, strings.NewReader(tx.String()), nil, "update-ref", "--stdin", "--no-deref")
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		// LC_ALL=C is fixed by Storage.command. Keep I/O failures distinct from stale inputs.
		detail := string(exit.Stderr)
		if change.Old == "" && (strings.Contains(detail, "reference already exists") || strings.Contains(detail, "exists; cannot create")) {
			return ErrRefExists
		}
		if strings.Contains(detail, "but expected") || strings.Contains(detail, "unable to resolve reference") ||
			strings.Contains(detail, "expected symref") || strings.Contains(detail, ".lock': File exists") {
			return ErrRefChanged
		}
	}
	return err
}

// CreateBranch pins the starting commit before attempting exclusive creation.
func (s *Storage) CreateBranch(ctx context.Context, r delivery.Repository, name, startRef string) error {
	if !delivery.ValidBranch(name) {
		return ErrInvalidQuery
	}
	b, err := s.browse(r)
	if err != nil {
		return err
	}
	oid, err := b.resolve(ctx, startRef)
	if err != nil {
		return err
	}
	return b.changeRef(ctx, delivery.Change{Ref: heads + name, New: oid}, refGuard{})
}

// DeleteBranch requires the original object and a stable default branch.
func (s *Storage) DeleteBranch(ctx context.Context, r delivery.Repository, name, expectedOID string) error {
	if !delivery.ValidBranch(name) || !fullOID(expectedOID) {
		return ErrInvalidQuery
	}
	if name == r.DefaultBranch {
		return ErrProtectedDefaultBranch
	}
	b, err := s.browse(r)
	if err != nil {
		return err
	}
	head, err := b.output(ctx, "symbolic-ref", "--quiet", "HEAD")
	if err != nil {
		return err
	}
	head = strings.TrimSuffix(head, "\n")
	if head == heads+name {
		return ErrProtectedDefaultBranch
	}
	return b.changeRef(ctx, delivery.Change{Ref: heads + name, Old: expectedOID}, refGuard{name: "HEAD", expected: head})
}

func validTag(name string) bool {
	return !strings.HasPrefix(name, "-") && validRemoteRef(tags+name)
}

func gitDate(i delivery.CommitIdentity) string {
	return fmt.Sprintf("%d %s", i.When.Unix(), i.When.Format("-0700"))
}

func validMessage(message string) bool {
	return strings.TrimSpace(message) != "" && !strings.ContainsRune(message, 0)
}

// CreateTag never replaces a published release, including an annotated tag.
func (s *Storage) CreateTag(ctx context.Context, r delivery.Repository, m delivery.TagMutation) error {
	if !validTag(m.Name) || m.Annotated && (!m.Tagger.Valid() || !validMessage(m.Message)) {
		return ErrInvalidQuery
	}
	b, err := s.browse(r)
	if err != nil {
		return err
	}
	oid, err := b.resolve(ctx, m.TargetRef)
	if err != nil {
		return err
	}
	if m.Annotated {
		body := fmt.Sprintf("object %s\ntype commit\ntag %s\ntagger %s <%s> %s\n\n%s\n",
			oid, m.Name, m.Tagger.Name, m.Tagger.Email, gitDate(m.Tagger), strings.TrimSuffix(m.Message, "\n"))
		oid, err = b.write(ctx, strings.NewReader(body), nil, "mktag")
		if err != nil {
			return err
		}
	}
	return b.changeRef(ctx, delivery.Change{Ref: tags + m.Name, New: oid}, refGuard{})
}

// DeleteTag compares the original tag object rather than its peeled target.
func (s *Storage) DeleteTag(ctx context.Context, r delivery.Repository, name, expectedOID string) error {
	if !validTag(name) || !fullOID(expectedOID) {
		return ErrInvalidQuery
	}
	b, err := s.browse(r)
	if err != nil {
		return err
	}
	return b.changeRef(ctx, delivery.Change{Ref: tags + name, Old: expectedOID}, refGuard{})
}

func (b browseRepo) branchTip(ctx context.Context, name, expected string) (string, error) {
	if !delivery.ValidBranch(name) || !fullOID(expected) {
		return "", ErrInvalidQuery
	}
	oid, err := b.resolve(ctx, heads+name)
	if errors.Is(err, ErrRefNotFound) || err == nil && !strings.EqualFold(oid, expected) {
		return "", ErrRefChanged
	}
	return oid, err
}

func (b browseRepo) commitTree(ctx context.Context, tree, message string, author, committer delivery.CommitIdentity, parents ...string) (string, error) {
	if !author.Valid() || !committer.Valid() || strings.ContainsRune(message, 0) {
		return "", ErrInvalidQuery
	}
	env := []string{
		"GIT_AUTHOR_NAME=" + author.Name, "GIT_AUTHOR_EMAIL=" + author.Email, "GIT_AUTHOR_DATE=@" + gitDate(author),
		"GIT_COMMITTER_NAME=" + committer.Name, "GIT_COMMITTER_EMAIL=" + committer.Email, "GIT_COMMITTER_DATE=@" + gitDate(committer),
	}
	args := []string{"commit-tree", tree}
	for _, parent := range parents {
		if parent != "" {
			args = append(args, "-p", parent)
		}
	}
	return b.write(ctx, strings.NewReader(message), env, args...)
}

func validateOperations(ops []delivery.FileOperation) error {
	if len(ops) == 0 {
		return ErrEmptyCommit
	}
	paths := make(map[string]bool, len(ops))
	for _, op := range ops {
		if !validPath(op.Path) || paths[op.Path] ||
			op.Mode != "" && op.Mode != "100644" && op.Mode != "100755" ||
			op.ExpectedBlobOID != "" && !fullOID(op.ExpectedBlobOID) {
			return ErrInvalidQuery
		}
		switch op.Kind {
		case delivery.FileCreate:
			if op.ExpectedBlobOID != "" {
				return ErrInvalidQuery
			}
		case delivery.FileUpdate, delivery.FileDelete:
		default:
			return ErrInvalidQuery
		}
		paths[op.Path] = true
	}
	// Check both directions before touching the index so batch order cannot
	// turn a directory replacement into an implicit recursive deletion.
	for p := range paths {
		for i, c := range p {
			if c == '/' && paths[p[:i]] {
				return ErrPathExists
			}
		}
		for component := range strings.SplitSeq(p, "/") {
			if strings.EqualFold(component, ".git") {
				return ErrInvalidQuery
			}
		}
	}
	return nil
}

func (b browseRepo) webBase(ctx context.Context, req delivery.WebCommitRequest) (string, error) {
	if !req.CreateBranch && req.ExpectedHeadOID != "" {
		return b.branchTip(ctx, req.Branch, req.ExpectedHeadOID)
	}
	base, err := b.resolve(ctx, req.BaseRef)
	if errors.Is(err, ErrEmptyRepository) && req.ExpectedHeadOID == "" && req.BaseRef == "" {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !req.CreateBranch || req.ExpectedHeadOID != "" && !strings.EqualFold(base, req.ExpectedHeadOID) {
		return "", ErrRefChanged
	}
	return base, nil
}

func (b browseRepo) editFile(ctx context.Context, env []string, base string, op delivery.FileOperation) error {
	var entry delivery.TreeEntry
	err := ErrPathNotFound
	if base != "" {
		entry, err = b.entry(ctx, base, op.Path)
	}
	if err != nil && !errors.Is(err, ErrPathNotFound) {
		return err
	}
	mode := op.Mode
	args := []string{"update-index"}
	if op.Kind == delivery.FileCreate {
		if err == nil {
			return ErrPathExists
		}
		mode = cmp.Or(mode, "100644")
		args = append(args, "--add")
	} else {
		if op.ExpectedBlobOID != "" && !strings.EqualFold(entry.OID, op.ExpectedBlobOID) {
			return ErrRefChanged
		}
		if err != nil {
			return err
		}
		if entry.Type != "blob" {
			return ErrNotAFile
		}
		if op.Kind == delivery.FileDelete {
			// --force-remove requires a working tree. A zero-mode index record
			// removes exactly one literal path even when it contains a newline.
			record := "0 " + strings.Repeat("0", len(entry.OID)) + "\t" + op.Path + "\x00"
			_, err = b.write(ctx, strings.NewReader(record), env, "update-index", "-z", "--index-info")
			return err
		}
		if entry.Mode != "100644" && entry.Mode != "100755" {
			return ErrNotAFile
		}
		mode = cmp.Or(mode, entry.Mode)
	}
	oid, err := b.write(ctx, bytes.NewReader(op.Content), env, "hash-object", "-w", "--stdin")
	if err != nil {
		return err
	}
	// Without --replace Git rejects an existing file anywhere above this path.
	_, err = b.write(ctx, nil, env, append(args, "--cacheinfo", mode, oid, op.Path)...)
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && bytes.Contains(exit.Stderr, []byte("both a file and as a directory")) {
		return ErrPathExists
	}
	return err
}

func (b browseRepo) webTree(ctx context.Context, base string, ops []delivery.FileOperation) (string, error) {
	tmp, err := os.MkdirTemp("", "solomast-index-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	env := []string{"GIT_INDEX_FILE=" + filepath.Join(tmp, "index")}
	if base != "" {
		if _, err = b.write(ctx, nil, env, "read-tree", base); err != nil {
			return "", err
		}
	}
	for _, op := range ops {
		if err = b.editFile(ctx, env, base, op); err != nil {
			return "", err
		}
	}
	tree, err := b.write(ctx, nil, env, "write-tree")
	if err != nil {
		return "", err
	}
	if base != "" {
		if err = b.requireChange(ctx, base, tree); err != nil {
			return "", err
		}
	}
	return tree, nil
}

func (b browseRepo) requireChange(ctx context.Context, base, tree string) error {
	out, err := b.output(ctx, "rev-parse", "--verify", base+"^{tree}")
	if err != nil {
		return err
	}
	if strings.TrimSpace(out) == tree {
		return ErrEmptyCommit
	}
	return nil
}

// ApplyWebCommit publishes a private index only if every requested edit succeeds.
func (s *Storage) ApplyWebCommit(ctx context.Context, r delivery.Repository, req delivery.WebCommitRequest) (delivery.WebCommitResult, error) {
	var result delivery.WebCommitResult
	if !delivery.ValidBranch(req.Branch) || !validMessage(req.Message) || !req.Author.Valid() || !req.Committer.Valid() ||
		!req.CreateBranch && req.BaseRef != "" || req.ExpectedHeadOID != "" && !fullOID(req.ExpectedHeadOID) {
		return result, ErrInvalidQuery
	}
	if err := validateOperations(req.Operations); err != nil {
		return result, err
	}
	b, err := s.browse(r)
	if err != nil {
		return result, err
	}
	base, err := b.webBase(ctx, req)
	if err != nil {
		return result, err
	}
	tree, err := b.webTree(ctx, base, req.Operations)
	if err != nil {
		return result, err
	}
	commit, err := b.commitTree(ctx, tree, req.Message, req.Author, req.Committer, base)
	if err != nil {
		return result, err
	}
	change := delivery.Change{Ref: heads + req.Branch, New: commit}
	if !req.CreateBranch {
		change.Old = base
	}
	if err = s.CheckPushLFS(ctx, r, []delivery.Change{change}, ""); err != nil {
		return result, err
	}
	if err = b.changeRef(ctx, change, refGuard{}); err != nil {
		return result, err
	}
	return delivery.WebCommitResult{Branch: req.Branch, BaseOID: base, CommitOID: commit, TreeOID: tree}, nil
}

type replayCommit struct {
	oid, parent, message string
	author               delivery.CommitIdentity
}

func (b browseRepo) replaySource(ctx context.Context, oid string, mainline int) (replayCommit, error) {
	var source replayCommit
	// %B keeps the original paragraph breaks, and %aI retains the author's offset.
	out, err := b.output(ctx, "show", "-s", "--no-show-signature", "--no-notes",
		"--format=format:%P%x00%an%x00%ae%x00%aI%x00%B", oid, "--")
	if err != nil {
		return source, err
	}
	fields := strings.SplitN(out, "\x00", 5)
	if len(fields) != 5 {
		return source, errMalformed
	}
	when, err := time.Parse(time.RFC3339, fields[3])
	if err != nil {
		return source, errMalformed
	}
	source.oid, source.message = oid, fields[4]
	source.author = delivery.CommitIdentity{Name: fields[1], Email: fields[2], When: when}
	parents := strings.Fields(fields[0])
	if mainline < 0 || mainline > len(parents) || mainline == 0 && len(parents) > 1 {
		return source, ErrInvalidQuery
	}
	if len(parents) == 0 {
		// A root diff has an empty base in the repository's own object format.
		source.parent, err = b.write(ctx, nil, nil, "mktree")
	} else {
		source.parent = parents[max(1, mainline)-1]
	}
	return source, err
}

func (b browseRepo) pick(ctx context.Context, tip string, source replayCommit, committer delivery.CommitIdentity) (string, string, error) {
	tree, err := b.mergeTree(ctx, source.parent, tip, source.oid)
	if err != nil {
		return "", "", err
	}
	if err = b.requireChange(ctx, tip, tree); err != nil {
		return "", "", err
	}
	commit, err := b.commitTree(ctx, tree, source.message, source.author, committer, tip)
	return commit, tree, err
}

// CherryPick applies one reachable change while preserving its original authorship.
func (s *Storage) CherryPick(ctx context.Context, r delivery.Repository, req delivery.CherryPickRequest) (delivery.CherryPickResult, error) {
	var result delivery.CherryPickResult
	if req.CommitRef == "" || !req.Committer.Valid() || req.MessageOverride != "" && !validMessage(req.MessageOverride) {
		return result, ErrInvalidQuery
	}
	b, err := s.browse(r)
	if err != nil {
		return result, err
	}
	tip, err := b.branchTip(ctx, req.TargetBranch, req.ExpectedHeadOID)
	if err != nil {
		return result, err
	}
	oid, err := b.resolve(ctx, req.CommitRef)
	if err != nil {
		return result, err
	}
	source, err := b.replaySource(ctx, oid, req.MainlineParent)
	if err != nil {
		return result, err
	}
	source.message = cmp.Or(req.MessageOverride, source.message)
	commit, tree, err := b.pick(ctx, tip, source, req.Committer)
	if err != nil {
		return result, err
	}
	change := delivery.Change{Ref: heads + req.TargetBranch, Old: tip, New: commit}
	if err = b.changeRef(ctx, change, refGuard{}); err != nil {
		return result, err
	}
	return delivery.CherryPickResult{Branch: req.TargetBranch, SourceCommitOID: oid, NewCommitOID: commit, TreeOID: tree}, nil
}
