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
	OriginTTL       time.Duration `json:",omitempty"`
	OriginExpires   int64         `json:",omitempty"`
	StableChecks    uint8         `json:",omitempty"`
	WireBytes       int64         `json:",omitempty"`
	Downloads       int64         `json:",omitempty"`
	LastDownload    int64         `json:",omitempty"` // Unix milliseconds of the last complete artifact GET.
	CheckedStale    bool          `json:",omitempty"` // The original response directives were evaluated for offline use.
	AllowStale      bool          `json:",omitempty"`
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

// HotUntil extends offline availability only for recently downloaded artifacts.
// Even continuous offline traffic cannot renew a representation indefinitely.
func (e CacheEntry) HotUntil(grace time.Duration) time.Time {
	if e.Downloads < 5 || e.LastDownload <= 0 {
		return time.Time{}
	}
	window := 2 * grace
	if e.Downloads >= 20 {
		window = 3 * grace
	}
	until := time.UnixMilli(e.LastDownload).Add(window)
	if cap := e.ExpireAt.Add(3 * grace); cap.Before(until) {
		return cap
	}
	return until
}
