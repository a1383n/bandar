package cache

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/a1383n/bandar/internal/core"
)

type RepositoryMetrics struct{ Hits, Misses, Stale, Failures atomic.Uint64 }

func (m *RepositoryMetrics) record(result string, err error) {
	switch result {
	case "hit":
		m.Hits.Add(1)
	case "miss":
		m.Misses.Add(1)
	case "stale":
		m.Stale.Add(1)
	}
	if err != nil {
		m.Failures.Add(1)
	}
}

func (e *Engine) Refresh(ctx context.Context, repo Repository, path string) error {
	release, ok := e.ReadLease()
	if !ok {
		return ErrBusy
	}
	defer release()
	entry, _, err := e.resolve(ctx, repo, path, refresh)
	if err == nil && entry.Status == 404 {
		return core.ErrNotFound
	}
	return err
}

func (e *Engine) Invalidate(ctx context.Context, repo Repository, path string) error {
	var err error
	if !e.Maintain(func() { err = e.metadata.Delete(ctx, core.CacheKey{Repository: repo.Identity, Path: path}) }) {
		return ErrBusy
	}
	return err
}

type RateLimit struct{ RetryAfter string }

func (*RateLimit) Error() string { return "upstream rate limited" }

var errUnavailable = errors.New("upstream temporarily unavailable")

func upstreamStatus(res *http.Response) error {
	switch res.StatusCode {
	case 429:
		value := res.Header.Get("Retry-After")
		if _, err := strconv.ParseUint(value, 10, 31); err != nil {
			if _, err = http.ParseTime(value); err != nil {
				value = ""
			}
		}
		return &RateLimit{RetryAfter: value}
	case 500, 502, 503, 504:
		return errUnavailable
	}
	return nil
}

func transientNetwork(err error) bool {
	var n net.Error
	return (errors.As(err, &n) && n.Timeout()) || errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ENETUNREACH)
}

func permitsFallback(h http.Header) bool {
	for _, line := range h.Values("Cache-Control") {
		for part := range strings.SplitSeq(line, ",") {
			name, _, _ := strings.Cut(part, "=")
			switch strings.ToLower(strings.TrimSpace(name)) {
			case "no-cache", "must-revalidate", "proxy-revalidate", "s-maxage":
				return false
			}
		}
	}
	return true
}

func canFallback(repo Repository, policy core.CachePolicy, old core.CacheEntry, err error, now time.Time) bool {
	return errors.Is(err, errUnavailable) && repo.StaleIfError > 0 && policy.Mode == core.CacheImmutable &&
		old.AllowStale && old.Status == 200 && old.ExpectedDigest == policy.ExpectedDigest && old.ExpectedDigest.Algorithm != "" &&
		now.Before(old.ExpireAt.Add(repo.StaleIfError)) && (old.SignedUntil.IsZero() || now.Before(old.SignedUntil))
}
