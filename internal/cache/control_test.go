package cache

import (
	"context"
	"crypto/x509"
	"errors"
	"io"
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
		{&net.DNSError{Name: "secret", IsNotFound: true}, "DNS name not found", true},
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

func TestReadMetadataLimit(t *testing.T) {
	for _, tc := range []struct {
		length       int64
		data, reason string
	}{
		{4, "abcd", ""},
		{5, "", "Content-Length 5 bytes, limit 4 bytes"},
		{-1, "abcdef", "received at least 5 bytes, limit 4 bytes"},
	} {
		body, err := readMetadata(&http.Response{ContentLength: tc.length, Body: io.NopCloser(strings.NewReader(tc.data))}, 4)
		if tc.reason == "" {
			if err != nil || string(body) != tc.data {
				t.Fatalf("exact limit: %v", err)
			}
		} else if err == nil || !strings.Contains(err.Error(), tc.reason) || body != nil {
			t.Fatalf("oversize: %v", err)
		}
	}
}

func TestOfflineBounds(t *testing.T) {
	now := time.Now()
	day := 24 * time.Hour
	repo := Repository{OfflineGrace: 30 * day}
	policy := core.CachePolicy{Mode: core.CacheRevalidate, Artifact: true}
	for _, tc := range []struct {
		expired, downloads, idle int64
		want                     bool
	}{
		{29, 0, 0, true}, {30, 4, 1, false}, {40, 5, 39, true}, {65, 5, 64, false}, {70, 20, 68, true}, {90, 100, 1, false},
	} {
		old := core.CacheEntry{Status: 200, AllowStale: true, ExpireAt: now.Add(-time.Duration(tc.expired) * day), Downloads: tc.downloads, LastDownload: now.Add(-time.Duration(tc.idle) * day).UnixMilli()}
		if canFallback(repo, policy, old, errUnavailable, now) != tc.want {
			t.Error(tc)
		}
		for _, err := range []error{core.ErrIntegrity, core.ErrNotFound, &RateLimit{}, context.Canceled, errors.Join(core.ErrIntegrity, errUnavailable)} {
			if canFallback(repo, policy, old, err, now) {
				t.Fatal(err)
			}
		}
		old.SignedUntil = now
		if canFallback(repo, policy, old, errUnavailable, now) {
			t.Fatal("signed expiry")
		}
		old.SignedUntil = time.Time{}
		old.AllowStale = false
		if canFallback(repo, policy, old, errUnavailable, now) {
			t.Fatal("restricted response")
		}
	}
}
