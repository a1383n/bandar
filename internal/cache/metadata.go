package cache

import (
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/a1383n/bandar/internal/core"
)

type bodyCounter struct {
	io.ReadCloser
	metrics *RepositoryMetrics
	n       int64
}

func (c *bodyCounter) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	c.n += int64(n)
	c.metrics.UpstreamBytes.Add(uint64(n))
	return n, err
}

// Bound both encoded input and decoded output (in readMetadata). The caller
// retains ownership of the original response body.
func readGzipMetadata(res *http.Response, limit int64) ([]byte, error) {
	if res.ContentLength > limit || len(res.Header.Values("Content-Encoding")) != 1 {
		return nil, errors.New("invalid or oversized gzip metadata")
	}
	input := &io.LimitedReader{R: res.Body, N: limit + 1}
	z, err := gzip.NewReader(input)
	if err != nil {
		return nil, errors.New("invalid gzip metadata")
	}
	defer z.Close()
	data, err := readMetadata(&http.Response{Body: z, ContentLength: -1}, limit)
	if input.N == 0 {
		return nil, errors.New("compressed metadata exceeds size limit")
	}
	return data, err
}

// ResolveArchiveMetadata uses the same cache and flight as a client request.
// Prefer an already cached install document over fetching another representation.
func (e *Engine) ResolveArchiveMetadata(ctx context.Context, repo Repository, path string) (core.CacheEntry, string, error) {
	if a, ok := repo.Protocol.(packageRegistry); ok && a.InstallVariant() != "" {
		key := core.CacheKey{Repository: repo.Identity, Path: path, Variant: a.InstallVariant()}
		item, err := e.metadata.Get(ctx, key)
		if err != nil && !errors.Is(err, core.ErrNotFound) {
			return item, "none", err
		}
		if err == nil && item.Status == 200 {
			repo.MetadataVariant = key.Variant
			if !time.Now().Before(item.ExpireAt) {
				key.Variant = ""
				full, err := e.metadata.Get(ctx, key)
				if err == nil && full.Status == 200 && time.Now().Before(full.ExpireAt) {
					repo.MetadataVariant = ""
				}
			}
		}
	}
	entry, result, err := e.Resolve(ctx, repo, path)
	if err != nil || entry.Status != http.StatusOK || result == "stale" {
		return entry, result, err
	}
	// Repair damaged metadata before consuming a download slot for its archive.
	f, err := e.Open(ctx, entry)
	if errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrIntegrity) {
		repo.MetadataVariant = entry.Key.Variant
		return e.Repair(ctx, repo, path)
	}
	if err != nil {
		return entry, result, err
	}
	return entry, result, f.Close()
}

// Keep origin constraints separate from the local adaptive ceiling. Age applies
// to the current response, while an omitted 304 directive inherits its old value.
func responseTTL(h http.Header, p core.CachePolicy, entry *core.CacheEntry, revalidated bool) (time.Duration, error) {
	if !revalidated || len(h.Values("Cache-Control")) > 0 {
		ttl, err := freshness(http.Header{"Cache-Control": h.Values("Cache-Control")}, 365*24*time.Hour)
		if err != nil {
			return 0, err
		}
		entry.OriginTTL = ttl
	}
	if value := h.Get("Expires"); value != "" {
		if date, err := http.ParseTime(value); err == nil {
			entry.OriginExpires = date.Unix()
		}
	}
	if revalidated && p.MaxTTL > p.TTL && entry.StableChecks < 8 {
		entry.StableChecks++
	}
	ttl := min(adaptiveTTL(p, *entry), entry.OriginTTL)
	if entry.OriginExpires != 0 {
		ttl = min(ttl, time.Until(time.Unix(entry.OriginExpires, 0)))
	}
	return freshness(h, ttl)
}

func adaptiveTTL(p core.CachePolicy, entry core.CacheEntry) time.Duration {
	if p.MaxTTL <= p.TTL || entry.Blob.Size < 1<<20 {
		return p.TTL
	}
	// Documents of at least 8 MiB grow on each confirmation, smaller ones every two.
	steps := min(entry.StableChecks, 8)
	if entry.Blob.Size < 8<<20 {
		steps /= 2
	}
	return min(p.MaxTTL, p.TTL<<steps)
}
