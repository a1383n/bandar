package core

import "time"

type CacheMode uint8

const (
	CacheBypass CacheMode = iota
	CacheRevalidate
	CacheImmutable
	CacheReject
)

type CachePolicy struct {
	Mode           CacheMode
	TTL            time.Duration
	ExpectedDigest Digest
}

type Protocol interface {
	Name() string
	Policy(key CacheKey) CachePolicy
}
