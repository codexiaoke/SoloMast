package gitexec

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"solomast/internal/delivery"
)

var _ delivery.LFSStorage = (*Storage)(nil)

// The store is private to the host. Reject links at every level, including
// links into another repository inside the same trusted root.
func lfsDir(parent string, create bool, parts ...string) (string, error) {
	for _, part := range parts {
		parent = filepath.Join(parent, part)
		if create {
			if err := os.Mkdir(parent, 0700); err != nil && !errors.Is(err, os.ErrExist) {
				return "", err
			}
		}
		info, err := os.Lstat(parent)
		if errors.Is(err, os.ErrNotExist) {
			return "", delivery.ErrLFSObjectNotFound
		}
		if err != nil {
			return "", err
		}
		if !info.IsDir() || info.Mode().Perm()&0077 != 0 {
			return "", errors.New("private LFS directory required")
		}
	}
	return parent, nil
}

func (s *Storage) lfsRoot(r delivery.Repository, create bool) (string, error) {
	if _, err := s.browse(r); err != nil {
		return "", err
	}
	return lfsDir(s.root, create, "lfs", r.ID)
}

func lfsStat(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, delivery.ErrLFSObjectNotFound
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("private LFS file required")
	}
	return info, nil
}

type lfsReader struct {
	ctx context.Context
	src io.Reader
}

func (r lfsReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.src.Read(p)
}

// PutLFSObject publishes only complete content, even if the client disconnects or retries.
func (s *Storage) PutLFSObject(ctx context.Context, r delivery.Repository, oid string, expectedSize int64, body io.Reader, maxObjectSize int64, beforePublish func(context.Context) error) error {
	if !delivery.ValidLFSOID(oid) {
		return delivery.ErrLFSInvalidOID
	}
	if maxObjectSize == 0 {
		maxObjectSize = delivery.DefaultLFSMaxObjectSize
	}
	if expectedSize > maxObjectSize {
		return delivery.ErrLFSObjectTooLarge
	}
	if expectedSize < 0 || body == nil {
		return delivery.ErrLFSSizeMismatch
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	root, err := s.lfsRoot(r, true)
	if err != nil {
		return err
	}
	staging, err := lfsDir(root, true, ".tmp")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(staging, "upload-")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	digest := sha256.New()
	reader := lfsReader{ctx, body}
	n, err := io.Copy(io.MultiWriter(tmp, digest), io.LimitReader(reader, expectedSize))
	closeErr := tmp.Close()
	if errors.Is(err, io.ErrUnexpectedEOF) || err == nil && n != expectedSize {
		return delivery.ErrLFSSizeMismatch
	}
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	// Probe just one extra byte without growing the file or overflowing the limit.
	if n, err = io.CopyN(io.Discard, reader, 1); n != 0 {
		return delivery.ErrLFSSizeMismatch
	}
	if !errors.Is(err, io.EOF) {
		return err
	}
	if hex.EncodeToString(digest.Sum(nil)) != oid {
		return delivery.ErrLFSDigestMismatch
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	dir, err := lfsDir(root, true, oid[:2], oid[2:4])
	if err != nil {
		return err
	}
	dst := filepath.Join(dir, oid)
	if _, err := lfsStat(dst); err != nil && !errors.Is(err, delivery.ErrLFSObjectNotFound) {
		return err
	}
	// Replacing even a duplicate refreshes its grace period for the upcoming push.
	if beforePublish != nil {
		if err := beforePublish(ctx); err != nil {
			return err
		}
	}
	return os.Rename(tmp.Name(), dst)
}

func (s *Storage) lfsObject(r delivery.Repository, oid string) (string, os.FileInfo, error) {
	if !delivery.ValidLFSOID(oid) {
		return "", nil, delivery.ErrLFSInvalidOID
	}
	root, err := s.lfsRoot(r, false)
	if err != nil {
		return "", nil, err
	}
	return lfsObjectAt(root, oid)
}

func lfsObjectAt(root, oid string) (string, os.FileInfo, error) {
	dir, err := lfsDir(root, false, oid[:2], oid[2:4])
	if err != nil {
		return "", nil, err
	}
	path := filepath.Join(dir, oid)
	info, err := lfsStat(path)
	return path, info, err
}

// HasLFSObject treats corruption as a missing upload so the client can repair it.
func (s *Storage) HasLFSObject(ctx context.Context, r delivery.Repository, oid string) (bool, int64, error) {
	path, _, err := s.lfsObject(r, oid)
	if errors.Is(err, delivery.ErrLFSObjectNotFound) {
		return false, 0, nil
	}
	if err != nil {
		return false, 0, err
	}
	sum, err := checksumFile(ctx, path, "")
	if err != nil {
		return false, 0, err
	}
	return sum.SHA256 == oid, sum.Size, nil
}

// OpenLFSObject returns a read-only handle owned by the caller.
func (s *Storage) OpenLFSObject(ctx context.Context, r delivery.Repository, oid string) (*os.File, int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	path, info, err := s.lfsObject(r, oid)
	if err != nil {
		return nil, 0, err
	}
	f, err := os.Open(filepath.Clean(path))
	if errors.Is(err, os.ErrNotExist) {
		return nil, 0, delivery.ErrLFSObjectNotFound
	}
	if err != nil {
		return nil, 0, err
	}
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) {
		_ = f.Close()
		return nil, 0, errors.New("LFS object changed during open")
	}
	return f, actual.Size(), nil
}

// ReferencedLFSOIDs limits downloads to regular files in branch and tag history.
// missingLFS uses --all, which also protects private review refs during collection.
func (s *Storage) ReferencedLFSOIDs(ctx context.Context, r delivery.Repository) (map[string]bool, error) {
	b, err := s.browse(r)
	if err != nil {
		return nil, err
	}
	cmd := b.command(ctx, "log", "--branches", "--tags", "--format=", "--raw", "--root", "-m",
		"--no-renames", "--no-abbrev", "--diff-filter=AMT")
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	oids := make(map[string]bool)
	err = scanVisibleLFS(ctx, b, out, oids)
	_ = out.Close()
	if err != nil {
		_ = cmd.Process.Kill()
	}
	waitErr := cmd.Wait()
	if err != nil || waitErr != nil {
		return nil, errors.Join(ctx.Err(), err, waitErr)
	}
	return oids, nil
}

func scanVisibleLFS(ctx context.Context, b browseRepo, out io.Reader, oids map[string]bool) error {
	var ids []string
	flush := func() error {
		pointers, err := scanPointers(ctx, b, ids, nil)
		for _, p := range pointers {
			oids[p.OID] = true
		}
		ids = ids[:0]
		return err
	}
	// Git quotes newlines and tabs in raw paths. Only the metadata before the
	// first tab matters here, keeping large histories out of the response buffer.
	scanner := bufio.NewScanner(out)
	for scanner.Scan() {
		if len(scanner.Bytes()) == 0 {
			continue
		}
		header, _, ok := bytes.Cut(scanner.Bytes(), []byte{'\t'})
		fields := bytes.Fields(header)
		if !ok || len(fields) != 5 || !fullOID(string(fields[3])) {
			return errMalformed
		}
		if bytes.HasPrefix(fields[1], []byte("100")) {
			ids = append(ids, string(fields[3]))
		}
		if len(ids) == 2048 {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if len(ids) > 0 {
		return flush()
	}
	return nil
}

// MissingLFSObjects preserves pointer locations and also checks incoming LFS
// digests supplied by the push hook before their refs have been published.
func (s *Storage) MissingLFSObjects(ctx context.Context, r delivery.Repository, extraOIDs ...string) ([]delivery.LFSPointerRef, error) {
	b, err := s.browse(r)
	if err != nil {
		return nil, err
	}
	pointers, err := missingLFS(ctx, b)
	if err != nil {
		return nil, err
	}
	var missing []delivery.LFSPointerRef
	seen := make(map[string]bool)
	for _, oid := range extraOIDs {
		pointers = append(pointers, delivery.LFSPointerRef{OID: oid})
	}
	for _, p := range pointers {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if seen[p.OID] {
			continue
		}
		seen[p.OID] = true
		found, size, err := s.HasLFSObject(ctx, r, p.OID)
		if err != nil {
			return nil, err
		}
		if !found || p.CommitOID != "" && p.Size != size {
			missing = append(missing, p)
		}
	}
	return missing, nil
}

// GCLFSObjects requires the repository writer lease so refs and snapshot pins
// cannot change between the history scan and removal of old orphan objects.
func (s *Storage) GCLFSObjects(ctx context.Context, r delivery.Repository, gracePeriod time.Duration, keepOIDs map[string]bool) (delivery.LFSGCResult, error) {
	var result delivery.LFSGCResult
	if gracePeriod < time.Hour {
		return result, errors.New("LFS grace period below one hour")
	}
	cutoff := time.Now().Add(-gracePeriod)
	b, err := s.browse(r)
	if err != nil {
		return result, err
	}
	root, err := lfsDir(s.root, false, "lfs", r.ID)
	if errors.Is(err, delivery.ErrLFSObjectNotFound) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	pointers, err := missingLFS(ctx, b)
	if err != nil {
		return result, err
	}
	live := make(map[string]bool, len(pointers))
	for _, p := range pointers {
		live[p.OID] = true
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return result, err
	}
	defer func() { _ = dir.Close() }()
	err = fs.WalkDir(dir.FS(), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		oid := entry.Name()
		if entry.IsDir() {
			if path != "." && (len(oid) != 2 || strings.Count(path, "/") > 1) {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() || !delivery.ValidLFSOID(oid) || path != oid[:2]+"/"+oid[2:4]+"/"+oid {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		result.ScannedObjects++
		if live[oid] || keepOIDs[oid] || !info.ModTime().Before(cutoff) {
			result.RetainedObjects++
			return nil
		}
		if err := dir.Remove(path); err != nil {
			return err
		}
		result.DeletedObjects++
		result.ReclaimedBytes += info.Size()
		return nil
	})
	return result, err
}

type missingLFSError struct{ oid string }

func (e *missingLFSError) Error() string { return "missing LFS object: " + e.oid }
func (e *missingLFSError) Unwrap() error { return delivery.ErrLFSObjectNotFound }

func (s *Storage) missingRevisionLFS(ctx context.Context, r delivery.Repository, b browseRepo, revs ...string) ([]delivery.LFSPointerRef, error) {
	pointers, err := revisionLFS(ctx, b, revs...)
	if err != nil {
		return nil, err
	}
	var missing []delivery.LFSPointerRef
	for _, p := range pointers {
		found, size, err := s.HasLFSObject(ctx, r, p.OID)
		if err != nil {
			return nil, err
		}
		if !found || size != p.Size {
			missing = append(missing, p)
		}
	}
	return missing, nil
}

// CheckPushLFS reads only newly reachable commits while receive-pack still owns the quarantine.
func (s Storage) CheckPushLFS(ctx context.Context, r delivery.Repository, changes []delivery.Change, quarantine string) error {
	var tips []string
	for _, c := range changes {
		if strings.Trim(c.New, "0") == "" {
			continue
		}
		if !fullOID(c.New) {
			return ErrInvalidQuery
		}
		tips = append(tips, c.New)
	}
	if len(tips) == 0 {
		return nil
	}
	b, err := s.browse(r)
	if err != nil {
		return err
	}
	// The hook supplies a basename only. Never import an arbitrary alternate object store.
	if quarantine != "" {
		if (!strings.HasPrefix(quarantine, "tmp_objdir-incoming-") && !strings.HasPrefix(quarantine, "incoming-")) || !backupName.MatchString(quarantine) {
			return ErrInvalidQuery
		}
		s.quarantine = filepath.Join(b.dir, "objects", quarantine)
		if err = checkDir(s.quarantine, false); err != nil {
			return err
		}
	}
	missing, err := s.missingRevisionLFS(ctx, r, b, append(tips, "--not", "--branches", "--tags")...)
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		return &missingLFSError{missing[0].OID}
	}
	return nil
}

// ReviewLFSOIDs protects snapshots outside the live bare repository's ref namespace.
func (s *Storage) ReviewLFSOIDs(ctx context.Context, r delivery.Repository) (map[string]bool, error) {
	if _, err := s.browse(r); err != nil {
		return nil, err
	}
	dir, err := lfsDir(s.root, false, "reviews", r.ID)
	if errors.Is(err, delivery.ErrLFSObjectNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	keep := map[string]bool{}
	for _, entry := range entries {
		pr, ok := strings.CutSuffix(entry.Name(), ".git")
		if !ok {
			continue
		}
		b, e := s.reviewRepo(ctx, r, pr, "")
		if e != nil {
			return nil, e
		}
		pointers, e := missingLFS(ctx, b)
		if e != nil {
			return nil, e
		}
		for _, p := range pointers {
			keep[p.OID] = true
		}
	}
	return keep, nil
}
