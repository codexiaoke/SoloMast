package gitexec

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
	"unsafe"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
	"solomast/internal/platform/redact"
)

const (
	backupVersion  = "solomast-git-backup-v1"
	bundleFile     = "repo.bundle"
	metadataFile   = "metadata.json"
	manifestFile   = "manifest.json"
	manifestDigest = "manifest.sha256"
	manifestLimit  = 64 << 20
)

var backupName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,127}$`)

func checkDir(path string, private bool) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || private && info.Mode().Perm()&0077 != 0 {
		return errors.New("unsafe Git storage directory")
	}
	return nil
}

func ensureDir(path string) error {
	if err := os.Mkdir(path, 0700); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	return checkDir(path, true)
}

func requireAbsent(path string) error {
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		if err != nil {
			return err
		}
		return ErrPathExists
	}
	return nil
}

func (s *Storage) checkBackupRoot() error {
	if err := checkDir(s.root, true); err != nil {
		return err
	}
	if info, err := os.Lstat(filepath.Join(s.root, ".solomast-git")); err != nil || !info.Mode().IsRegular() {
		return errors.New("invalid Git storage marker")
	}
	return s.check()
}

func (s *Storage) backupPath(backupID string, create bool) (string, error) {
	if !backupName.MatchString(backupID) {
		return "", errors.New("invalid backup ID")
	}
	if err := s.checkBackupRoot(); err != nil {
		return "", err
	}
	base := filepath.Join(s.root, "backups")
	if create {
		if err := ensureDir(base); err != nil {
			return "", err
		}
	} else if err := checkDir(base, true); err != nil {
		return "", err
	}
	return filepath.Join(base, backupID), nil
}

// Reject sensitive fields even inside arrays and duplicate JSON keys. The caller
// must also sanitize free text before supplying a collaboration snapshot.
func validateMetadata(data []byte) error {
	if len(data) == 0 {
		return nil
	}
	if !utf8.Valid(data) || !json.Valid(data) {
		return errors.New("invalid backup metadata JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	for {
		token, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return errors.New("invalid backup metadata JSON")
		}
		value, ok := token.(string)
		if !ok {
			continue
		}
		if strings.Contains(value, "PRIVATE KEY-----") {
			return errors.New("private key in backup metadata")
		}
		if rest := bytes.TrimLeft(data[dec.InputOffset():], " \t\r\n"); len(rest) > 0 && rest[0] == ':' {
			key := strings.ToLower(strings.ReplaceAll(value, "-", "_"))
			if redact.IsSensitiveKey(key) || strings.Contains(key, "privatekey") || strings.Contains(key, "accesscode") || strings.Contains(key, "databaseurl") {
				return errors.New("sensitive field in backup metadata")
			}
		}
	}
}

func openBackupDir(path string) (*os.File, error) {
	return os.OpenFile(filepath.Clean(path), os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
}

// Read in batches so a single oversized directory cannot exhaust memory before
// the entry limit takes effect. Only actual directory entries supply file paths.
func walkFiles(ctx context.Context, root string, limit int, visit func(string) error) error {
	return walkTree(ctx, root, limit, visit, nil)
}

func walkTree(ctx context.Context, root string, limit int, visit func(string) error, finishDir func(*os.File) error) error {
	var walk func(string, int) error
	walk = func(rel string, depth int) error {
		if depth > 64 {
			return errors.New("backup directory depth exceeded")
		}
		dir, err := openBackupDir(filepath.Join(root, rel))
		if err != nil {
			return err
		}
		defer func() { _ = dir.Close() }()
		for {
			if err := ctx.Err(); err != nil {
				return err
			}
			entries, err := dir.ReadDir(128)
			if errors.Is(err, io.EOF) {
				if finishDir != nil {
					return finishDir(dir)
				}
				return nil
			}
			if err != nil {
				return err
			}
			limit -= len(entries)
			if limit < 0 {
				return errors.New("backup entry limit exceeded")
			}
			for _, entry := range entries {
				name := filepath.Join(rel, entry.Name())
				if !utf8.ValidString(name) || strings.ContainsAny(name, "\\:") || len(name) > 4096 {
					return errors.New("invalid backup file name")
				}
				switch {
				case entry.IsDir():
					err = walk(name, depth+1)
				case entry.Type().IsRegular():
					err = visit(name)
				default:
					return errors.New("symlink or special file in backup source")
				}
				if err != nil {
					return err
				}
			}
		}
	}
	return walk("", 0)
}

func openRegular(path string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Clean(path), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
		_ = f.Close()
		return nil, errors.New("regular backup file required")
	}
	return f, nil
}

type backupReader struct {
	ctx context.Context
	r   io.Reader
}

func (r backupReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

func checksumFile(ctx context.Context, source, copyTo string) (delivery.BackupFileChecksum, error) {
	var sum delivery.BackupFileChecksum
	f, err := openRegular(source)
	if err != nil {
		return sum, err
	}
	defer func() { _ = f.Close() }()
	hash := sha256.New()
	var w io.Writer = hash
	var dst *os.File
	if copyTo != "" {
		if err := os.MkdirAll(filepath.Dir(copyTo), 0700); err != nil {
			return sum, err
		}
		dst, err = os.OpenFile(filepath.Clean(copyTo), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return sum, err
		}
		w = io.MultiWriter(hash, dst)
	}
	sum.Size, err = io.Copy(w, backupReader{ctx, f})
	if dst != nil {
		err = errors.Join(err, dst.Close())
	}
	sum.SHA256 = hex.EncodeToString(hash.Sum(nil))
	return sum, err
}

func walkAssets(ctx context.Context, source string, visit func(string) error) error {
	for _, path := range []string{filepath.Dir(source), source} {
		if err := checkDir(path, false); errors.Is(err, os.ErrNotExist) {
			return nil
		} else if err != nil {
			return err
		}
	}
	return walkFiles(ctx, source, 100000, visit)
}

func assets(ctx context.Context, source, dest string, lfs bool) ([]delivery.BackupFileChecksum, error) {
	files := []delivery.BackupFileChecksum{}
	err := walkAssets(ctx, source, func(rel string) error {
		var target string
		if dest != "" {
			target = filepath.Join(dest, rel)
		}
		sum, err := checksumFile(ctx, filepath.Join(source, rel), target)
		if err != nil {
			return err
		}
		sum.RelativePath = filepath.ToSlash(rel)
		if lfs {
			sum.OID = sum.SHA256
		}
		files = append(files, sum)
		return nil
	})
	slices.SortFunc(files, func(a, b delivery.BackupFileChecksum) int { return strings.Compare(a.RelativePath, b.RelativePath) })
	return files, err
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (s *Storage) liveSnapshot(ctx context.Context, repo delivery.Repository) (delivery.BackupManifest, error) {
	m := delivery.BackupManifest{Version: backupVersion, WorkspaceID: repo.WorkspaceID, RepositoryID: repo.ID,
		RepositoryName: repo.Name, CreatedAt: time.Now().UTC(), Notes: []string{"External credentials and host configuration are excluded."}}
	if _, err := id.ParseWorkspace(repo.WorkspaceID); err != nil {
		return m, err
	}
	dir, err := s.path(repo)
	if err != nil {
		return m, err
	}
	// Git opens its own files, so reject links and external object stores before
	// even reading the identity marker or running a Git subprocess.
	if err = walkFiles(ctx, dir, 1<<20, func(rel string) error {
		switch rel {
		case "objects/info/alternates", "objects/info/http-alternates", "commondir", "shallow":
			return errors.New("self-contained Git repository required")
		}
		return nil
	}); err != nil {
		return m, err
	}
	b, err := s.browse(repo)
	if err != nil {
		return m, err
	}
	format, err := b.output(ctx, "rev-parse", "--show-object-format")
	if err != nil {
		return m, err
	}
	m.ObjectFormat = strings.TrimSpace(format)
	if m.ObjectFormat != "sha1" && m.ObjectFormat != "sha256" {
		return m, errors.New("unsupported Git object format")
	}
	head, err := b.output(ctx, "symbolic-ref", "HEAD")
	if err != nil {
		return m, fmt.Errorf("read backup HEAD: %w", err)
	}
	var ok bool
	m.DefaultBranch, ok = strings.CutPrefix(strings.TrimSuffix(head, "\n"), heads)
	if !ok || !delivery.ValidBranch(m.DefaultBranch) {
		return m, errors.New("invalid backup HEAD")
	}
	m.Refs, err = s.Refs(ctx, repo)
	m.EmptyRepository = len(m.Refs) == 0
	return m, err
}

func (s *Storage) createBundle(ctx context.Context, repo delivery.Repository, dir string, portable bool) (delivery.BackupManifest, error) {
	m, err := s.liveSnapshot(ctx, repo)
	if err != nil || portable && m.EmptyRepository {
		return m, err
	}
	b, err := s.browse(repo)
	if err != nil {
		return m, err
	}
	if m.EmptyRepository {
		// A repository can retain private review history after losing its last
		// branch. Preserve that history in --all without publishing private refs.
		err := b.command(ctx, "show-ref", "--quiet").Run()
		if noMatch(err) {
			return m, nil
		}
		if err != nil {
			return m, fmt.Errorf("check internal Git refs: %w", err)
		}
		m.EmptyRepository = false
	}
	path := filepath.Join(dir, bundleFile)
	args := []string{"bundle", "create", path}
	if portable {
		// A client export must not expose private review or maintenance refs.
		args = append(args, "--branches", "--tags")
		if slices.ContainsFunc(m.Refs, func(r delivery.Ref) bool { return r.Name == heads+m.DefaultBranch }) {
			args = append(args, "HEAD")
		}
	} else {
		args = append(args, "--all")
	}
	if err := b.command(ctx, args...).Run(); err != nil {
		return m, fmt.Errorf("create Git bundle: %w", err)
	}
	if err := os.Chmod(path, 0600); err != nil {
		return m, err
	}
	return m, nil
}

// CreateBackup publishes only after a full restore drill. The caller holds the
// repository writer lease across Git, collaboration metadata and asset storage.
func (s *Storage) CreateBackup(ctx context.Context, repo delivery.Repository, backupID string, metadataJSON []byte) (delivery.BackupManifest, delivery.BackupVerification, error) {
	var m delivery.BackupManifest
	v := delivery.BackupVerification{BackupID: backupID}
	dst, err := s.backupPath(backupID, true)
	if err != nil {
		return m, v, err
	}
	if err = requireAbsent(dst); err != nil {
		return m, v, err
	}
	if err = validateMetadata(metadataJSON); err != nil {
		return m, v, err
	}
	tmp := filepath.Join(filepath.Dir(dst), ".tmp-"+backupID)
	if err = os.Mkdir(tmp, 0700); err != nil {
		return m, v, err
	}
	defer func() {
		if tmp != "" {
			_ = os.RemoveAll(tmp)
		}
	}()
	m, err = s.createBundle(ctx, repo, tmp, false)
	if err != nil {
		return m, v, err
	}
	m.BackupID = backupID
	if !m.EmptyRepository {
		sum, err := checksumFile(ctx, filepath.Join(tmp, bundleFile), "")
		if err != nil {
			return m, v, err
		}
		m.BundleSize, m.BundleSHA256 = sum.Size, sum.SHA256
	}
	if len(metadataJSON) != 0 {
		m.MetadataSHA256 = digest(metadataJSON)
		if err = os.WriteFile(filepath.Join(tmp, metadataFile), metadataJSON, 0600); err != nil {
			return m, v, err
		}
	}
	m.LFSObjects, err = assets(ctx, filepath.Join(s.root, "lfs", repo.ID), filepath.Join(tmp, "lfs"), true)
	if err != nil {
		return m, v, fmt.Errorf("archive LFS: %w", err)
	}
	m.Attachments, err = assets(ctx, filepath.Join(s.root, "attachments", repo.ID), filepath.Join(tmp, "attachments"), false)
	if err != nil {
		return m, v, fmt.Errorf("archive attachments: %w", err)
	}
	data, err := json.Marshal(m)
	if err != nil {
		return m, v, err
	}
	if len(data) > manifestLimit {
		return m, v, ErrFileTooLarge
	}
	if err = os.WriteFile(filepath.Join(tmp, manifestFile), data, 0600); err != nil {
		return m, v, err
	}
	if err = os.WriteFile(filepath.Join(tmp, manifestDigest), []byte(digest(data)), 0600); err != nil {
		return m, v, err
	}
	v, err = s.VerifyBackupDir(ctx, tmp)
	if err != nil {
		return m, v, err
	}
	if err = ctx.Err(); err != nil {
		return m, v, err
	}
	if err = syncTree(ctx, tmp); err != nil {
		return m, v, err
	}
	if err = os.Rename(tmp, dst); err != nil {
		return m, v, err
	}
	// A retry can take ownership of the temporary name immediately after publication.
	tmp = ""
	return m, v, syncDir(filepath.Dir(dst))
}

func readBackupFile(path string, limit int64) ([]byte, error) {
	f, err := openRegular(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(data)) > limit {
		return nil, ErrFileTooLarge
	}
	return data, err
}

func loadManifest(dir, backupID string) (delivery.BackupManifest, error) {
	var m delivery.BackupManifest
	if err := checkDir(dir, true); err != nil {
		return m, err
	}
	data, err := readBackupFile(filepath.Join(dir, manifestFile), manifestLimit)
	if err != nil {
		return m, fmt.Errorf("read backup manifest: %w", err)
	}
	sum, err := readBackupFile(filepath.Join(dir, manifestDigest), 64)
	if err != nil || string(sum) != digest(data) {
		return m, errors.New("manifest.json checksum mismatch")
	}
	if err = json.Unmarshal(data, &m); err != nil {
		return m, errors.New("invalid backup manifest JSON")
	}
	if _, err := id.ParseWorkspace(m.WorkspaceID); err != nil || m.Version != backupVersion ||
		m.BackupID != backupID || !id.ValidRepository(m.RepositoryID) || !delivery.ValidBranch(m.DefaultBranch) ||
		m.CreatedAt.IsZero() || (m.ObjectFormat != "sha1" && m.ObjectFormat != "sha256") ||
		m.EmptyRepository && (len(m.Refs) != 0 || m.BundleSize != 0 || m.BundleSHA256 != "") {
		return m, errors.New("invalid backup manifest")
	}
	for _, r := range m.Refs {
		if !validRemoteRef(r.Name) || !strings.HasPrefix(r.Name, heads) && !strings.HasPrefix(r.Name, tags) ||
			!validOID(r.OID) || (len(r.OID) == 64) != (m.ObjectFormat == "sha256") {
			return m, errors.New("invalid backup ref")
		}
	}
	return m, nil
}

func checkPayload(ctx context.Context, dir string, m delivery.BackupManifest) error {
	root, err := openBackupDir(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	allowed := map[string]bool{
		manifestFile: true, manifestDigest: true,
		bundleFile: !m.EmptyRepository, metadataFile: m.MetadataSHA256 != "",
		"lfs": len(m.LFSObjects) != 0, "attachments": len(m.Attachments) != 0,
	}
	// One extra entry suffices to reject surplus files in a large directory.
	entries, err := root.ReadDir(len(allowed) + 1)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !allowed[entry.Name()] {
			return errors.New("unexpected backup directory entry")
		}
	}
	if !m.EmptyRepository {
		sum, err := checksumFile(ctx, filepath.Join(dir, bundleFile), "")
		if err != nil {
			return fmt.Errorf("read repo.bundle: %w", err)
		}
		if sum.Size != m.BundleSize || sum.SHA256 != m.BundleSHA256 {
			return errors.New("repo.bundle size or checksum mismatch")
		}
	}
	if m.MetadataSHA256 != "" {
		sum, err := checksumFile(ctx, filepath.Join(dir, metadataFile), "")
		if err != nil {
			return fmt.Errorf("read metadata.json: %w", err)
		}
		if sum.SHA256 != m.MetadataSHA256 {
			return errors.New("metadata.json checksum mismatch")
		}
	}
	return checkAssets(ctx, dir, m)
}

func checkAssets(ctx context.Context, dir string, m delivery.BackupManifest) error {
	for _, group := range []struct {
		name  string
		files []delivery.BackupFileChecksum
	}{{"lfs", m.LFSObjects}, {"attachments", m.Attachments}} {
		// Never open a manifest path. Enumerating the tree also detects injected files.
		got, err := assets(ctx, filepath.Join(dir, group.name), "", group.name == "lfs")
		if err != nil {
			return fmt.Errorf("read %s: %w", group.name, err)
		}
		if !slices.Equal(got, group.files) {
			return fmt.Errorf("%s inventory or checksum mismatch", group.name)
		}
	}
	return nil
}

func (s *Storage) unpack(ctx context.Context, target, bundle string, m delivery.BackupManifest, drill bool) error {
	if err := s.command(ctx, "-c", "core.hooksPath=/dev/null", "init", "--bare", "--template=",
		"--object-format="+m.ObjectFormat, "--initial-branch="+m.DefaultBranch, target).Run(); err != nil {
		return fmt.Errorf("initialize recovery repository: %w", err)
	}
	b := browseRepo{s, target}
	if !m.EmptyRepository {
		if err := b.command(ctx, "bundle", "verify", bundle).Run(); err != nil {
			return fmt.Errorf("verify Git bundle: %w", err)
		}
		var expectedHEAD string
		for _, ref := range m.Refs {
			if ref.Name == heads+m.DefaultBranch {
				expectedHEAD = ref.OID + " HEAD\n"
				break
			}
		}
		head, err := b.output(ctx, "bundle", "list-heads", bundle, "HEAD")
		if err != nil || head != expectedHEAD {
			return errors.New("bundle HEAD differs from backup")
		}
		// Fixed refspecs exclude internal refs and avoid constructing options from the manifest.
		cmd := b.command(ctx, "-c", "core.hooksPath=/dev/null", "-c", "fetch.fsckObjects=true",
			"fetch", "--no-tags", "--no-recurse-submodules", "--no-write-fetch-head", "--no-auto-maintenance",
			"--", bundle, heads+"*:"+heads+"*", tags+"*:"+tags+"*")
		// Only a disposable drill needs the private refs in a full bundle for LFS reachability.
		if drill {
			cmd.Args = append(cmd.Args, "refs/*:refs/verification/*")
		}
		cmd.Env = append(cmd.Env, "GIT_ALLOW_PROTOCOL=file")
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("fetch Git bundle: %w", err)
		}
	}
	head, err := b.output(ctx, "symbolic-ref", "HEAD")
	if err != nil || head != heads+m.DefaultBranch+"\n" {
		return errors.New("restored HEAD differs from backup")
	}
	out, err := b.output(ctx, "for-each-ref", "--format=%(objectname) %(refname)", heads, tags)
	if err != nil {
		return err
	}
	var expected strings.Builder
	for _, ref := range m.Refs {
		expected.WriteString(ref.OID + " " + ref.Name + "\n")
	}
	if out != expected.String() {
		return errors.New("restored refs differ from backup")
	}
	if err = b.command(ctx, "fsck", "--full", "--strict").Run(); err != nil {
		return fmt.Errorf("git fsck --full --strict: %w", err)
	}
	return nil
}

func sampleBlobs(ctx context.Context, b browseRepo, m delivery.BackupManifest) (int, error) {
	if len(m.Refs) == 0 {
		return 0, nil
	}
	// The prefix ends on an exact object boundary for both SHA-1 and SHA-256.
	limit := int64(5 * (len(m.Refs[0].OID) + 1))
	out, _, err := b.read(ctx, limit, "rev-list", "--objects", "--all", "--no-object-names", "--filter=object:type=blob", "--filter-provided-objects")
	if err != nil {
		return 0, err
	}
	count := 0
	for line := range strings.Lines(string(out)) {
		oid := strings.TrimSuffix(line, "\n")
		if !validOID(oid) {
			return count, errMalformed
		}
		if err := b.command(ctx, "cat-file", "blob", oid).Run(); err != nil {
			return count, fmt.Errorf("read historical blob: %w", err)
		}
		count++
	}
	return count, nil
}

func (s *Storage) drill(ctx context.Context, dir string, m delivery.BackupManifest, v *delivery.BackupVerification, portable *[]delivery.LFSPointerRef) error {
	tmp, err := s.stagingPath(id.NewOperation().String(), true)
	if err != nil {
		return err
	}
	if err = os.Mkdir(tmp, 0700); err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if err = s.unpack(ctx, tmp, filepath.Join(dir, bundleFile), m, true); err != nil {
		return err
	}
	b := browseRepo{s, tmp}
	// Scan the frozen bundle, including historical pointers that vanished from the latest trees.
	pointers, err := missingLFS(ctx, b)
	if err != nil {
		return err
	}
	if portable != nil {
		*portable = pointers
	} else if err = checkInventory(dir, m, pointers); err != nil {
		return err
	}
	v.FsckPassed = true
	v.SampledBlobCount, err = sampleBlobs(ctx, browseRepo{s, tmp}, m)
	return err
}

// VerifyBackupDir accepts only the private temporary or published directory of a backup.
func (s *Storage) VerifyBackupDir(ctx context.Context, dir string) (delivery.BackupVerification, error) {
	backupID := strings.TrimPrefix(filepath.Base(dir), ".tmp-")
	_, v, err := s.verifyBackup(ctx, backupID, dir)
	return v, err
}

// VerifyBackup replays a published backup into a disposable empty object database.
func (s *Storage) VerifyBackup(ctx context.Context, backupID string) (delivery.BackupVerification, error) {
	_, v, err := s.verifyBackup(ctx, backupID, "")
	return v, err
}

func (s *Storage) verifyBackup(ctx context.Context, backupID, dir string) (m delivery.BackupManifest, v delivery.BackupVerification, err error) {
	v.BackupID = backupID
	defer func() {
		if err != nil {
			if ctx.Err() != nil {
				err = ctx.Err()
			}
			message := err.Error()
			if failure, ok := errors.AsType[*os.PathError](err); ok {
				message = strings.ReplaceAll(message, failure.Path, "<backup file>")
			}
			v.Errors = []string{message}
		} else {
			v.Valid = true
		}
	}()
	path, err := s.backupPath(backupID, false)
	if err != nil {
		return m, v, err
	}
	if dir == "" {
		dir = path
	} else if dir != path && dir != filepath.Join(filepath.Dir(path), ".tmp-"+backupID) {
		return m, v, errors.New("invalid backup directory")
	}
	m, err = loadManifest(dir, backupID)
	if err != nil {
		return m, v, err
	}
	v.RefCount = len(m.Refs)
	if err = checkPayload(ctx, dir, m); err != nil {
		return m, v, err
	}
	v.ChecksumMatches = true
	err = s.drill(ctx, dir, m, &v, nil)
	return m, v, err
}

// PreviewRestore compares a verified recovery point with live refs, including tag objects.
func (s *Storage) PreviewRestore(ctx context.Context, backupID string, target delivery.Repository, overwrite bool) (delivery.RestorePreview, error) {
	m, _, err := s.verifyBackup(ctx, backupID, "")
	if err != nil {
		return delivery.RestorePreview{}, err
	}
	return s.preview(ctx, m, target, overwrite)
}

func (s *Storage) preview(ctx context.Context, m delivery.BackupManifest, target delivery.Repository, overwrite bool) (delivery.RestorePreview, error) {
	p := delivery.RestorePreview{BackupID: m.BackupID, TargetRepositoryID: target.ID, Overwrite: overwrite}
	if target.WorkspaceID != m.WorkspaceID {
		return p, errors.New("backup workspace mismatch")
	}
	dst, err := s.path(target)
	if err != nil {
		return p, err
	}
	if !overwrite {
		if err := requireAbsent(dst); err != nil {
			return p, err
		}
		p.AddedRefs = m.Refs
		return p, nil
	}
	current, err := s.liveSnapshot(ctx, target)
	if err != nil {
		return p, err
	}
	p.ObjectFormatMismatch = current.ObjectFormat != m.ObjectFormat
	tips := make(map[string]string, len(current.Refs))
	for _, r := range current.Refs {
		tips[r.Name] = r.OID
	}
	for _, r := range m.Refs {
		switch oid, ok := tips[r.Name]; {
		case !ok:
			p.AddedRefs = append(p.AddedRefs, r)
		case oid != r.OID:
			p.UpdatedRefs = append(p.UpdatedRefs, delivery.RefDiff{Name: r.Name, CurrentOID: oid, BackupOID: r.OID})
		}
		delete(tips, r.Name)
	}
	for _, r := range current.Refs {
		if _, ok := tips[r.Name]; ok {
			p.RemovedRefs = append(p.RemovedRefs, r)
		}
	}
	return p, nil
}

// An ordinary pair of renames leaves no repository at the live path after a
// crash between calls. Linux renameat2 and Darwin renameatx_np share the same
// five-argument ABI and exchange flag, but have different syscall numbers.
func exchangeDirectories(a, b string) error {
	var trap uintptr
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "darwin/arm64", "darwin/amd64":
		trap = 488
	case "linux/amd64":
		trap = 316
	case "linux/arm64", "linux/riscv64", "linux/loong64":
		trap = 276
	default:
		return errors.New("atomic directory exchange unavailable")
	}
	if !filepath.IsAbs(a) || !filepath.IsAbs(b) {
		return ErrInvalidQuery
	}
	from, err := syscall.BytePtrFromString(a)
	if err != nil {
		return err
	}
	to, err := syscall.BytePtrFromString(b)
	if err != nil {
		return err
	}
	// Both paths are absolute, so neither directory descriptor is consulted.
	//nolint:gosec // G103: Syscall6 takes live NUL-terminated paths as uintptr arguments only for the duration of this call.
	_, _, errno := syscall.Syscall6(trap, 0, uintptr(unsafe.Pointer(from)), 0, uintptr(unsafe.Pointer(to)), 2, 0)
	if errno != 0 {
		return fmt.Errorf("exchange recovery directories: %w", errno)
	}
	return nil
}

type restoreMove struct {
	staged, live string
	replace      bool
}

func (m restoreMove) apply(reverse bool) error {
	var err error
	if m.replace {
		if err = checkDir(m.live, false); err != nil {
			return err
		}
		err = exchangeDirectories(m.staged, m.live)
	} else if reverse {
		err = os.Rename(m.live, m.staged)
	} else {
		err = os.Rename(m.staged, m.live)
	}
	if err != nil {
		return err
	}
	// A successful rename followed by a failed sync is not a failed rename.
	if err = errors.Join(syncDir(filepath.Dir(m.live)), syncDir(filepath.Dir(m.staged))); err != nil {
		return errors.Join(ErrRestoreUncertain, err)
	}
	return nil
}

func publishRestore(moves []restoreMove) error {
	// The repository is the commit point. Undo already installed assets in
	// reverse order even if the caller cancels during the switch.
	for i, move := range moves {
		if err := move.apply(false); err != nil {
			if errors.Is(err, ErrRestoreUncertain) {
				return err
			}
			for _, prev := range slices.Backward(moves[:i]) {
				if undo := prev.apply(true); undo != nil {
					err = errors.Join(ErrRestoreUncertain, err, fmt.Errorf("roll back restored assets: %w", undo))
				}
			}
			return err
		}
	}
	return nil
}

func (s *Storage) assetMoves(tmp, repoID string, overwrite bool) ([]restoreMove, error) {
	var moves []restoreMove
	const name = "lfs"
	base := filepath.Join(s.root, name)
	if err := checkDir(base, false); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	live := filepath.Join(base, repoID)
	staged := filepath.Join(tmp, name)
	err := checkDir(live, false)
	if err == nil {
		if !overwrite {
			return nil, ErrPathExists
		}
		// An empty recovery point must displace any post-backup files too.
		if err := ensureDir(staged); err != nil {
			return nil, err
		}
		moves = append(moves, restoreMove{staged, live, true})
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	} else if err := checkDir(staged, true); err == nil {
		if err := os.Mkdir(base, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		moves = append(moves, restoreMove{staged, live, false})
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return moves, nil
}

// RestoreBackup requires exclusive ownership of the target through publication.
// A verified pre-restore-<operation> backup remains available after an overwrite.
func (s *Storage) RestoreBackup(ctx context.Context, backupID, opID string, target delivery.Repository, overwrite bool, guard RestoreGuard) error {
	if _, err := id.ParseOperation(opID); err != nil {
		return err
	}
	m, _, err := s.verifyBackup(ctx, backupID, "")
	if err != nil {
		return err
	}
	if guard.ManifestDigest != "" && guard.ManifestDigest != delivery.ManifestDigest(m) {
		return errors.New("backup changed after preview")
	}
	p, err := s.preview(ctx, m, target, overwrite)
	if err != nil {
		return err
	}
	if p.ObjectFormatMismatch {
		return errors.New("restore object format mismatch")
	}
	dir, err := s.stagingPath(opID, true)
	if err != nil {
		return err
	}
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	preserve := false
	defer func() {
		if dir != "" && !preserve {
			_ = os.RemoveAll(dir)
		}
	}()
	tmp, err := os.MkdirTemp(filepath.Dir(dir), ".restore-")
	if err != nil {
		return err
	}
	defer func() {
		if !preserve {
			_ = os.RemoveAll(tmp)
		}
	}()
	source, err := s.backupPath(backupID, false)
	if err != nil {
		return err
	}
	// Pin the exact bytes used by Git even if the archive changes after the drill.
	bundle := filepath.Join(tmp, bundleFile)
	if !m.EmptyRepository {
		sum, err := checksumFile(ctx, filepath.Join(source, bundleFile), bundle)
		if err != nil {
			return err
		}
		if sum.Size != m.BundleSize || sum.SHA256 != m.BundleSHA256 {
			return errors.New("bundle changed after verification")
		}
	}
	if err = s.unpack(ctx, dir, bundle, m, false); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(dir, "solomast-id"), []byte(identity(target)), 0600); err != nil {
		return err
	}
	// A new registration has no release rows. On overwrite, the pre-restore drill
	// checks all live attachments, so replacing their directory would only resurrect deleted files.
	if err = restoreLFS(ctx, source, tmp, m); err != nil {
		return err
	}
	moves, err := s.assetMoves(tmp, target.ID, overwrite)
	if err != nil {
		return err
	}
	dst, err := s.path(target)
	if err != nil {
		return err
	}
	if overwrite {
		if err = os.WriteFile(filepath.Join(dir, "solomast-restore"), []byte(opID), 0600); err != nil {
			return err
		}
		// Flush the operation marker and all Git objects before making the directory exchangeable.
		if err = syncTree(ctx, dir); err != nil {
			return err
		}
		for _, move := range moves {
			if err = syncTree(ctx, move.staged); err != nil {
				return err
			}
		}
		if err = errors.Join(syncDir(tmp), syncDir(filepath.Dir(dir))); err != nil {
			return err
		}
		if _, _, err := s.CreateBackup(ctx, target, "pre-restore-"+opID, guard.Metadata); err != nil {
			return fmt.Errorf("create pre-restore backup: %w", err)
		}
	} else if err = requireAbsent(dst); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	journal := restoreJournal{OperationID: opID, WorkspaceID: target.WorkspaceID, RepositoryID: target.ID, BackupID: backupID, ManifestDigest: delivery.ManifestDigest(m), AssetStage: filepath.Base(tmp)}
	if overwrite {
		if err = journal.save(s.root, "staged"); err != nil {
			return err
		}
		if guard.BeforeSwap != nil {
			if err = guard.BeforeSwap(ctx); err != nil {
				return err
			}
		}
		if err = journal.save(s.root, "swapping"); err != nil {
			return err
		}
	}
	err = publishRestore(append(moves, restoreMove{dir, dst, overwrite}))
	if err != nil {
		preserve = errors.Is(err, ErrRestoreUncertain)
		return err
	}
	if !overwrite {
		dir = ""
		return nil
	}
	// From this point no error authorizes removal of the previous directories or release of the fence.
	preserve = true
	if err = journal.save(s.root, "swapped"); err != nil {
		return errors.Join(ErrRestoreUncertain, err)
	}
	if err = s.verifyPublication(ctx, target, m, journal); err != nil {
		return errors.Join(ErrRestoreUncertain, err)
	}
	preserve = false
	return nil
}

func restoreLFS(ctx context.Context, source, tmp string, m delivery.BackupManifest) error {
	got, err := assets(ctx, filepath.Join(source, "lfs"), filepath.Join(tmp, "lfs"), true)
	if err != nil {
		return err
	}
	if !slices.Equal(got, m.LFSObjects) {
		return errors.New("LFS inventory changed after verification")
	}
	return nil
}

func tarEntry(ctx context.Context, w *tar.Writer, name string, size int64, r io.Reader) error {
	if err := w.WriteHeader(&tar.Header{Name: name, Size: size, Mode: 0600, Typeflag: tar.TypeReg}); err != nil {
		return err
	}
	n, err := io.Copy(w, backupReader{ctx, r})
	if err != nil {
		return err
	}
	if n != size {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func tarFile(ctx context.Context, w *tar.Writer, name, path string) error {
	f, err := openRegular(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	return tarEntry(ctx, w, name, st.Size(), f)
}

func lfsRelative(oid string) string { return oid[:2] + "/" + oid[2:4] + "/" + oid }

func checkInventory(dir string, m delivery.BackupManifest, pointers []delivery.LFSPointerRef) error {
	files := make(map[string]delivery.BackupFileChecksum, len(m.LFSObjects))
	for _, f := range m.LFSObjects {
		files[f.RelativePath] = f
	}
	for _, p := range pointers {
		f, ok := files[lfsRelative(p.OID)]
		if !ok || f.Size != p.Size || f.SHA256 != p.OID {
			return fmt.Errorf("missing or corrupt LFS object: %s", p.OID)
		}
	}
	if m.MetadataSHA256 == "" {
		return nil
	}
	data, err := readBackupFile(filepath.Join(dir, metadataFile), manifestLimit)
	if err != nil {
		return err
	}
	selection, err := delivery.SelectExport(data, true)
	if err != nil {
		return err
	}
	return m.CheckAttachments(selection.Attachments)
}

func tarAsset(ctx context.Context, w *tar.Writer, name, path string, size int64, want string) error {
	f, err := openRegular(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	sum := sha256.New()
	// A truncated response can still expose bytes. Check the approved digest before emitting a header.
	n, err := io.Copy(sum, backupReader{ctx, f})
	if err != nil {
		return err
	}
	if n != size || hex.EncodeToString(sum.Sum(nil)) != want {
		return errors.New("export asset checksum mismatch")
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return tarEntry(ctx, w, name, size, f)
}

// ExportRepository streams a portable archive under the same writer lease as
// CreateBackup. The caller must discard partial output on any error.
func (s *Storage) ExportRepository(ctx context.Context, repo delivery.Repository, selection delivery.ExportSelection, w io.Writer) error {
	metadataJSON := selection.Metadata
	if w == nil {
		return ErrInvalidQuery
	}
	if len(metadataJSON) == 0 {
		metadataJSON = []byte("{}")
	}
	if err := validateMetadata(metadataJSON); err != nil {
		return err
	}
	if err := s.checkBackupRoot(); err != nil {
		return err
	}
	dir, err := s.stagingPath(id.NewOperation().String(), true)
	if err != nil {
		return err
	}
	if err = os.Mkdir(dir, 0700); err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	m, err := s.createBundle(ctx, repo, dir, true)
	if err != nil {
		return err
	}
	var pointers []delivery.LFSPointerRef
	if err = s.drill(ctx, dir, m, &delivery.BackupVerification{}, &pointers); err != nil {
		return err
	}
	export := delivery.ExportManifest{RepositoryID: m.RepositoryID, RepositoryName: m.RepositoryName, DefaultBranch: m.DefaultBranch,
		ObjectFormat: m.ObjectFormat, Refs: m.Refs, GeneratedAt: m.CreatedAt, MetadataFile: metadataFile}
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	if !m.EmptyRepository {
		export.BundleFile = bundleFile
		if err = tarFile(ctx, tw, bundleFile, filepath.Join(dir, bundleFile)); err != nil {
			return err
		}
	}
	if err = tarEntry(ctx, tw, metadataFile, int64(len(metadataJSON)), bytes.NewReader(metadataJSON)); err != nil {
		return err
	}
	for _, p := range pointers {
		path, _, e := s.lfsObject(repo, p.OID)
		if e != nil {
			return e
		}
		if e = tarAsset(ctx, tw, "lfs/"+lfsRelative(p.OID), path, p.Size, p.OID); e != nil {
			return e
		}
		export.LFSCount++
	}
	for _, item := range selection.Attachments {
		path, e := s.attachmentPath(repo, item.ID, false)
		if e != nil {
			return e
		}
		if e = tarAsset(ctx, tw, "attachments/"+item.ID, path, item.SizeBytes, item.SHA256); e != nil {
			return e
		}
		export.AttachmentCount++
	}
	data, err := json.Marshal(export)
	if err != nil {
		return err
	}
	if err = tarEntry(ctx, tw, "export-manifest.json", int64(len(data)), bytes.NewReader(data)); err != nil {
		return err
	}
	if err = tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}
