// Package storage defines the unified object-storage adapter contract shared by
// built-in S3-compatible implementations and out-of-process plugin proxies.
package storage

import (
	"context"
	"io"
)

// Adapter abstracts object storage operations for artifacts, backups, and exports.
type Adapter interface {
	ProviderID() string
	PutObject(ctx context.Context, bucket, key string, body io.Reader, size int64) error
	GetObject(ctx context.Context, bucket, key string) (io.ReadCloser, error)
	DeleteObject(ctx context.Context, bucket, key string) error
}
