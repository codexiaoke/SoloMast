package gitexec

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
)

func (s *Storage) attachmentPath(r delivery.Repository, key string, create bool) (string, error) {
	if !id.ValidGitAttachment(key) {
		return "", ErrInvalidQuery
	}
	if _, err := s.browse(r); err != nil {
		return "", err
	}
	// Apply the same private, link-free directory policy as the LFS object store.
	root, err := lfsDir(s.root, create, "attachments", r.ID)
	if errors.Is(err, delivery.ErrLFSObjectNotFound) {
		return "", ErrPathNotFound
	}
	if err != nil {
		return "", err
	}
	return filepath.Join(root, key), nil
}

// PutAttachment publishes a verified file atomically under the host writer lease.
func (s *Storage) PutAttachment(ctx context.Context, r delivery.Repository, key string, want delivery.AttachmentDigest, body io.Reader) (delivery.AttachmentDigest, error) {
	var got delivery.AttachmentDigest
	if !want.Valid() || body == nil {
		return got, ErrInvalidQuery
	}
	path, err := s.attachmentPath(r, key, true)
	if err != nil {
		return got, err
	}
	if _, err = os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		if err == nil {
			err = ErrPathExists
		}
		return got, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-")
	if err != nil {
		return got, err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(hash, tmp), io.LimitReader(lfsReader{ctx, body}, want.SizeBytes+1))
	closeErr := tmp.Close()
	if err != nil {
		return got, err
	}
	if closeErr != nil {
		return got, closeErr
	}
	got = delivery.AttachmentDigest{SizeBytes: n, SHA256: hex.EncodeToString(hash.Sum(nil))}
	if got != want {
		return got, ErrInvalidQuery
	}
	if err = ctx.Err(); err != nil {
		return got, err
	}
	return got, os.Rename(tmp.Name(), path)
}

// OpenAttachment rejects links and non-private files before returning a stream.
func (s *Storage) OpenAttachment(r delivery.Repository, key string) (*os.File, int64, error) {
	path, err := s.attachmentPath(r, key, false)
	if err != nil {
		return nil, 0, err
	}
	info, err := lfsStat(path)
	if errors.Is(err, delivery.ErrLFSObjectNotFound) {
		return nil, 0, ErrPathNotFound
	}
	if err != nil {
		return nil, 0, err
	}
	if info.Size() > delivery.MaxAttachmentSize {
		return nil, 0, ErrFileTooLarge
	}
	f, err := os.OpenInRoot(filepath.Dir(path), key)
	if err != nil {
		return nil, 0, err
	}
	current, err := f.Stat()
	if err != nil || !os.SameFile(info, current) {
		_ = f.Close()
		return nil, 0, ErrPathNotFound
	}
	return f, info.Size(), nil
}

// DeleteAttachment never removes a directory or a symbolic link.
func (s *Storage) DeleteAttachment(r delivery.Repository, key string) error {
	path, err := s.attachmentPath(r, key, false)
	if errors.Is(err, ErrPathNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err = lfsStat(path); errors.Is(err, delivery.ErrLFSObjectNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return os.Remove(path)
}
