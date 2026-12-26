package cache

import (
	"context"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/a1383n/bandar/internal/core"
)

func TestFallbackBounds(t *testing.T) {
	now := time.Now()
	d := core.Digest{Algorithm: "sha256", Value: "fixture"}
	policy := core.CachePolicy{Mode: core.CacheImmutable, ExpectedDigest: d}
	repo := Repository{StaleIfError: time.Minute}
	old := core.CacheEntry{Status: 200, ExpireAt: now.Add(-time.Second), AllowStale: true, ExpectedDigest: d}
	if !canFallback(repo, policy, old, errUnavailable, now) || canFallback(repo, policy, old, errUnavailable, now.Add(time.Minute)) || canFallback(repo, policy, old, core.ErrIntegrity, now) {
		t.Fatal("bad outage boundary")
	}
	old.SignedUntil = now
	if canFallback(repo, policy, old, errUnavailable, now) {
		t.Fatal("expired signature")
	}
	for _, v := range []string{"no-cache", "max-age=0, MUST-revalidate", "proxy-revalidate", "s-maxage=5"} {
		if permitsFallback(http.Header{"Cache-Control": {v}}) {
			t.Fatal(v)
		}
	}
}

func TestFreshnessRejectsUnsafeReuse(t *testing.T) {
	for _, value := range []string{"private = \"header\"", "no-store "} {
		if _, err := freshness(http.Header{"Cache-Control": {value}}, time.Hour); err == nil {
			t.Error(value)
		}
	}
	for _, h := range []http.Header{
		{"Age": {"2147483648"}}, {"Age": {"0", "100"}}, {"Cache-Control": {"no-cache = \"header\""}},
	} {
		if ttl, err := freshness(h, time.Hour); err != nil || ttl != 0 {
			t.Fatal(h, ttl, err)
		}
	}
}

func TestFetchDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		cause     error
		reason    string
		transient bool
	}{
		{context.DeadlineExceeded, "timeout", true},
		{&net.DNSError{Name: "secret", IsNotFound: true}, "DNS name not found", false},
		{x509.HostnameError{Host: "secret"}, "TLS certificate hostname mismatch", false},
		{errors.New("secret"), "transport error", false},
	} {
		wrapped := &url.Error{Op: "Get", URL: "https://secret/", Err: tc.cause}
		err := requestFailure(wrapped, true)
		if errors.Is(err, errUnavailable) != tc.transient || !strings.Contains(err.Error(), tc.reason) || strings.Contains(err.Error(), "secret") {
			t.Errorf("unexpected diagnostic: %v", err)
		}
		if errors.Is(requestFailure(wrapped, false), errUnavailable) {
			t.Error("unexpected fallback")
		}
	}
	err := upstreamStatus(&http.Response{StatusCode: 503})
	if !errors.Is(err, errUnavailable) || !strings.Contains(err.Error(), "HTTP 503") {
		t.Fatal(err)
	}
}
