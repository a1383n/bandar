package cache

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/a1383n/bandar/internal/core"
	"github.com/a1383n/bandar/internal/telemetry"
)

type RepositoryMetrics struct {
	UpstreamBytes, CompressionSaved, RevalidatedBytes atomic.Uint64
	Hits, Misses, Stale, Failures                     atomic.Uint64
	Negative, Bypass, Invalidations                   atomic.Uint64
	Downloaded, Served, Saved                         atomic.Uint64
	Retries, Limited, Timeouts                        atomic.Uint64
	TokenHits, TokenMisses                            atomic.Uint64
	Up, LastSuccess                                   atomic.Int64
	Latency                                           telemetry.Histogram
}

func (m *RepositoryMetrics) Token(hit bool) {
	if hit {
		m.TokenHits.Add(1)
	} else {
		m.TokenMisses.Add(1)
	}
}

func (m *RepositoryMetrics) ObserveResponse(res *http.Response, err error, elapsed time.Duration) {
	m.Latency.Observe(elapsed)
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		m.Timeouts.Add(1)
	}
	if err != nil {
		m.Up.Store(-1)
		return
	}
	if res.StatusCode == 429 {
		m.Limited.Add(1)
	}
	if res.StatusCode >= 500 || res.StatusCode == 429 || res.StatusCode == 401 || res.StatusCode == 403 {
		m.Up.Store(-1)
	} else {
		m.Up.Store(1)
	}
	if res.StatusCode >= 200 && res.StatusCode < 400 {
		m.LastSuccess.Store(time.Now().Unix())
	}
}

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
	if !e.Maintain(func() {
		key := core.CacheKey{Repository: repo.Identity, Path: path}
		err = e.metadata.Delete(ctx, key)
		if a, ok := repo.Protocol.(packageRegistry); ok && a.InstallVariant() != "" && repo.Protocol.Metadata(path) {
			key.Variant = a.InstallVariant()
			err = errors.Join(err, e.metadata.Delete(ctx, key))
		}
	}) {
		return ErrBusy
	}
	if err == nil && repo.Metrics != nil {
		repo.Metrics.Invalidations.Add(1)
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
		return fmt.Errorf("%w: HTTP %d", errUnavailable, res.StatusCode)
	}
	return nil
}

func transientNetwork(err error) bool {
	var dns *net.DNSError
	var n net.Error
	return errors.As(err, &dns) || errors.Is(err, syscall.EHOSTUNREACH) || (errors.As(err, &n) && n.Timeout()) || errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ENETUNREACH)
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
	if !errors.Is(err, errUnavailable) || errors.Is(err, core.ErrIntegrity) || !old.AllowStale || old.Status != http.StatusOK ||
		(!old.SignedUntil.IsZero() && !now.Before(old.SignedUntil)) {
		return false
	}
	grace := repo.OfflineGrace
	if policy.Mode == core.CacheImmutable {
		if policy.ExpectedDigest.Algorithm == "" || policy.ExpectedDigest != old.ExpectedDigest {
			return false
		}
		grace = max(grace, repo.StaleIfError)
	} else if policy.Mode != core.CacheRevalidate {
		return false
	}
	if grace <= 0 {
		return false
	}
	if now.Before(old.ExpireAt.Add(grace)) {
		return true
	}
	return policy.Artifact && repo.OfflineGrace > 0 && now.Before(old.HotUntil(repo.OfflineGrace))
}

// Never print the raw transport error. It may include a URL, credentials,
// redirect target or untrusted response text.
func requestFailure(err error, allowFallback bool) error {
	reason := transportReason(err)
	if allowFallback && transientNetwork(err) {
		return fmt.Errorf("%w: %s", errUnavailable, reason)
	}
	return fmt.Errorf("upstream request failed: %s", reason)
}

func transportReason(err error) string {
	var safe interface{ SafeReason() string }
	var dns *net.DNSError
	var code syscall.Errno
	var network net.Error
	var invalid x509.CertificateInvalidError
	var unknown x509.UnknownAuthorityError
	var hostname x509.HostnameError
	switch {
	case errors.As(err, &safe):
		return safe.SafeReason()
	case errors.Is(err, context.Canceled):
		return "request canceled"
	case errors.As(err, &dns):
		if dns.IsNotFound {
			return "DNS name not found"
		}
		if dns.IsTimeout {
			return "DNS lookup timed out"
		}
		return "DNS lookup failed"
	case errors.As(err, &code):
		return code.Error()
	case errors.As(err, &network) && network.Timeout():
		return "timeout"
	case errors.As(err, &unknown):
		return "TLS certificate signed by unknown authority"
	case errors.As(err, &hostname):
		return "TLS certificate hostname mismatch"
	case errors.As(err, &invalid):
		if invalid.Reason == x509.Expired {
			return "TLS certificate expired or not yet valid"
		}
		return "invalid TLS certificate"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return "upstream closed connection prematurely"
	}
	for errors.Unwrap(err) != nil {
		err = errors.Unwrap(err)
	}
	return fmt.Sprintf("transport error (%T)", err)
}
