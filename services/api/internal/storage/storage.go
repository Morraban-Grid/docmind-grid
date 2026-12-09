// Package storage abstracts object storage (MinIO / S3).
package storage

import (
	"context"
	"io"
)

// ObjectStorage stores and removes binary objects.
type ObjectStorage interface {
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
	Delete(ctx context.Context, key string) error
}
