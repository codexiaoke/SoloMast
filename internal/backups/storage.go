package backups

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	maxManifestReadBytes = 2 << 20
	maxSectionReadBytes  = 64 << 20
)

// DiskArchiveStorage stores verified .tar.gz workspace backups under a bounded root directory.
type DiskArchiveStorage struct {
	root string
}

// NewDiskArchiveStorage initializes a directory-confined archive storage backend.
func NewDiskArchiveStorage(root string) (*DiskArchiveStorage, error) {
	cleaned := filepath.Clean(strings.TrimSpace(root))
	if cleaned == "" || cleaned == "." {
		return nil, errors.New("backups storage root is required")
	}
	if err := os.MkdirAll(cleaned, 0o700); err != nil {
		return nil, fmt.Errorf("create backups root: %w", err)
	}
	return &DiskArchiveStorage{root: cleaned}, nil
}

func (s *DiskArchiveStorage) safePath(relPath string) (string, error) {
	cleanRel := filepath.Clean(strings.TrimSpace(relPath))
	if cleanRel == "" || cleanRel == "." || filepath.IsAbs(cleanRel) || strings.HasPrefix(cleanRel, "..") {
		return "", errors.New("invalid backup archive path")
	}
	full := filepath.Join(s.root, cleanRel)
	relCheck, err := filepath.Rel(s.root, full)
	if err != nil || strings.HasPrefix(relCheck, "..") {
		return "", errors.New("backup archive path escapes storage root")
	}
	return full, nil
}

// WriteArchive atomically builds a deterministic .tar.gz archive and returns its size and SHA-256 hex digest.
func (s *DiskArchiveStorage) WriteArchive(relPath string, manifest Manifest, sections ExportPayload) (int64, string, error) {
	destPath, err := s.safePath(relPath)
	if err != nil {
		return 0, "", err
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o700); err != nil {
		return 0, "", fmt.Errorf("create archive dir: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(destPath), "wbkp-*.tmp")
	if err != nil {
		return 0, "", fmt.Errorf("create temp archive: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	hasher := sha256.New()
	cw := &countingWriter{w: io.MultiWriter(tmp, hasher)}
	gz := gzip.NewWriter(cw)
	tw := tar.NewWriter(gz)

	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		_ = tmp.Close()
		return 0, "", fmt.Errorf("marshal manifest: %w", err)
	}
	if err := writeTarEntry(tw, "manifest.json", manifestBytes, manifest.CreatedAt); err != nil {
		_ = tmp.Close()
		return 0, "", err
	}

	names := make([]string, 0, len(sections))
	for k := range sections {
		names = append(names, k)
	}
	slices.Sort(names)
	for _, name := range names {
		rows := sections[name].Rows
		if rows == nil {
			rows = []map[string]any{}
		}
		raw, merr := json.MarshalIndent(rows, "", "  ")
		if merr != nil {
			_ = tmp.Close()
			return 0, "", fmt.Errorf("marshal section %s: %w", name, merr)
		}
		if err := writeTarEntry(tw, "sections/"+name+".json", raw, manifest.CreatedAt); err != nil {
			_ = tmp.Close()
			return 0, "", err
		}
	}

	if err := tw.Close(); err != nil {
		_ = tmp.Close()
		return 0, "", fmt.Errorf("close tar writer: %w", err)
	}
	if err := gz.Close(); err != nil {
		_ = tmp.Close()
		return 0, "", fmt.Errorf("close gzip writer: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return 0, "", fmt.Errorf("sync archive: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return 0, "", fmt.Errorf("close temp archive: %w", err)
	}
	if err := os.Chmod(tmpName, 0o600); err != nil {
		return 0, "", fmt.Errorf("chmod archive: %w", err)
	}
	if err := os.Rename(tmpName, destPath); err != nil {
		return 0, "", fmt.Errorf("publish archive: %w", err)
	}
	cleanup = false
	return cw.n, hex.EncodeToString(hasher.Sum(nil)), nil
}

// VerifyArchive recomputes the archive's SHA-256 digest and parses manifest.json from the gzip/tar stream.
func (s *DiskArchiveStorage) VerifyArchive(relPath, expectedSHA256 string) (bool, string, Manifest, string) {
	fullPath, err := s.safePath(relPath)
	if err != nil {
		return false, "", Manifest{}, err.Error()
	}
	f, err := os.Open(fullPath) //nolint:gosec // G304: path validated by safePath within storage root
	if err != nil {
		return false, "", Manifest{}, "backup archive missing on disk"
	}
	defer func() { _ = f.Close() }()

	hasher := sha256.New()
	if _, err := io.Copy(hasher, f); err != nil {
		return false, "", Manifest{}, "failed reading backup archive"
	}
	computed := hex.EncodeToString(hasher.Sum(nil))
	if !strings.EqualFold(computed, strings.TrimSpace(expectedSHA256)) {
		return false, computed, Manifest{}, "SHA-256 checksum mismatch (archive may be corrupted or modified)"
	}

	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return false, computed, Manifest{}, "failed rewinding archive"
	}
	gz, err := gzip.NewReader(f)
	if err != nil {
		return false, computed, Manifest{}, "invalid gzip stream"
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)

	var manifest Manifest
	foundManifest := false
	for {
		hdr, terr := tr.Next()
		if errors.Is(terr, io.EOF) {
			break
		}
		if terr != nil {
			return false, computed, Manifest{}, "corrupted tar archive stream"
		}
		if hdr.Name == "manifest.json" {
			raw, rerr := io.ReadAll(io.LimitReader(tr, maxManifestReadBytes))
			if rerr != nil {
				return false, computed, Manifest{}, "unable to read manifest.json"
			}
			if uerr := json.Unmarshal(raw, &manifest); uerr != nil {
				return false, computed, Manifest{}, "invalid manifest.json payload"
			}
			foundManifest = true
		} else {
			if _, cerr := io.Copy(io.Discard, io.LimitReader(tr, maxSectionReadBytes)); cerr != nil {
				return false, computed, Manifest{}, "corrupted section entry in archive"
			}
		}
	}
	if !foundManifest {
		return false, computed, Manifest{}, "manifest.json missing from archive"
	}
	return true, computed, manifest, ""
}

// OpenArchive opens a verified archive file for streaming download.
func (s *DiskArchiveStorage) OpenArchive(relPath string) (io.ReadCloser, int64, error) {
	fullPath, err := s.safePath(relPath)
	if err != nil {
		return nil, 0, err
	}
	f, err := os.Open(fullPath) //nolint:gosec // G304: path validated by safePath within storage root
	if err != nil {
		if os.IsNotExist(err) {
			return nil, 0, ErrNotFound
		}
		return nil, 0, err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, 0, err
	}
	return f, st.Size(), nil
}

// DeleteArchive removes an archive file from disk if present.
func (s *DiskArchiveStorage) DeleteArchive(relPath string) error {
	fullPath, err := s.safePath(relPath)
	if err != nil {
		return err
	}
	if err := os.Remove(fullPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func writeTarEntry(tw *tar.Writer, name string, data []byte, modTime time.Time) error {
	hdr := &tar.Header{
		Name:    name,
		Mode:    0o600,
		Size:    int64(len(data)),
		ModTime: modTime.UTC(),
	}
	if err := tw.WriteHeader(hdr); err != nil {
		return fmt.Errorf("write tar header %s: %w", name, err)
	}
	if _, err := tw.Write(data); err != nil {
		return fmt.Errorf("write tar body %s: %w", name, err)
	}
	return nil
}

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}
