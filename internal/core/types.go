package core

import "time"

type CacheKey struct {
	Repository string
	Path       string
	Query      string
	Variant    string
}

type Digest struct {
	Algorithm string
	Value     string
}

type Blob struct {
	Digest Digest
	Size   int64
}

type CacheEntry struct {
	Key          CacheKey
	Blob         Blob
	ContentType  string
	ETag         string
	LastModified string
	CreatedAt    time.Time
	ExpireAt     time.Time
}
