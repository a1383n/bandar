package core

import (
	"context"
	"errors"
	"io"
)

var ErrNotFound = errors.New("resource not found")
var ErrIntegrity = errors.New("integrity validation failed")

type BlobStore interface {
	Put(
		ctx context.Context,
		reader io.Reader,
		expected *Digest,
	) (Blob, error)

	Open(
		ctx context.Context,
		digest Digest,
	) (io.ReadCloser, error)

	Delete(
		ctx context.Context,
		digest Digest,
	) error
}

type MetadataStore interface {
	RecordDownload(context.Context, CacheEntry) error
	Delete(context.Context, CacheKey) error
	Get(
		ctx context.Context,
		key CacheKey,
	) (CacheEntry, error)

	Put(
		ctx context.Context,
		entry CacheEntry,
	) error
}
