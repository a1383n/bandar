package cache

import (
	"net/http"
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
