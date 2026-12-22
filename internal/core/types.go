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

type Integrity struct {
	Digest     Digest
	Size       int64
	Expires    time.Time
	Generation string
}

type CacheEntry struct {
	AllowStale      bool `json:",omitempty"`
	Generation      string
	ExpectedDigest  Digest
	Key             CacheKey
	Blob            Blob
	ContentType     string
	ContentEncoding string
	SignedUntil     time.Time
	Status          int
	ETag            string
	LastModified    string
	CreatedAt       time.Time
	ExpireAt        time.Time
}
