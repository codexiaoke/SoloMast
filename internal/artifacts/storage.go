package artifacts

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ErrPayloadTooLarge indicates an uploaded artifact exceeded the configured byte ceiling.
var ErrPayloadTooLarge = errors.New("artifacts: file exceeds maximum allowed size")

// DiskStorage stores release binaries safely beneath a root directory with atomic writes.
type DiskStorage struct {
	root string
}

// NewDiskStorage constructs a DiskStorage rooted at rootDir.
func NewDiskStorage(rootDir string) (*DiskStorage, error) {
	cleaned := filepath.Clean(strings.TrimSpace(rootDir))
	if cleaned == "" || cleaned == "." {
		return nil, errors.New("artifacts storage root directory is required")
	}
	abs, err := filepath.Abs(cleaned)
	if err != nil {
		return nil, fmt.Errorf("resolve artifacts root: %w", err)
	}
	if err := os.MkdirAll(abs, 0o750); err != nil {
		return nil, fmt.Errorf("create artifacts root: %w", err)
	}
	return &DiskStorage{root: abs}, nil
}

func (d *DiskStorage) resolve(relPath string) (string, error) {
	clean := filepath.Clean(relPath)
	if clean == "." || clean == "" || filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
		return "", errors.New("invalid relative artifact path")
	}
	full := filepath.Join(d.root, clean)
	if full != d.root && !strings.HasPrefix(full, d.root+string(os.PathSeparator)) {
		return "", errors.New("artifact path escapes storage root")
	}
	return full, nil
}

// Save streams r to a temporary file inside the target directory, verifies the size cap,
// computes SHA-256, and atomically renames the file into place.
func (d *DiskStorage) Save(relPath string, r io.Reader, maxBytes int64) (int64, string, error) {
	target, err := d.resolve(relPath)
	if err != nil {
		return 0, "", err
	}
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return 0, "", fmt.Errorf("create artifact directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".upload-*")
	if err != nil {
		return 0, "", fmt.Errorf("create temp artifact file: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()

	h := sha256.New()
	limited := io.LimitReader(r, maxBytes+1)
	written, err := io.Copy(io.MultiWriter(tmp, h), limited)
	if err != nil {
		return 0, "", fmt.Errorf("write artifact payload: %w", err)
	}
	if written > maxBytes {
		return 0, "", ErrPayloadTooLarge
	}
	if err := tmp.Chmod(0o640); err != nil {
		return 0, "", fmt.Errorf("chmod artifact file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return 0, "", fmt.Errorf("close artifact file: %w", err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return 0, "", fmt.Errorf("publish artifact file: %w", err)
	}
	cleanup = false
	return written, hex.EncodeToString(h.Sum(nil)), nil
}

// Open opens a stored artifact for streaming downloads.
func (d *DiskStorage) Open(relPath string) (io.ReadCloser, error) {
	target, err := d.resolve(relPath)
	if err != nil {
		return nil, err
	}
	//nolint:gosec // G304: resolve() strictly constrains target inside DiskStorage.root with no traversal.
	f, err := os.Open(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("open artifact file: %w", err)
	}
	return f, nil
}

// Delete removes a stored artifact file if present.
func (d *DiskStorage) Delete(relPath string) error {
	target, err := d.resolve(relPath)
	if err != nil {
		return err
	}
	if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete artifact file: %w", err)
	}
	return nil
}
