package cache

import (
	"net/http"
	"testing"
	"time"

	"github.com/a1383n/bandar/internal/core"
)

func TestAdaptiveRevalidation(t *testing.T) {
	p := core.CachePolicy{TTL: 5 * time.Minute, MaxTTL: time.Hour}
	for _, tc := range []struct {
		size int64
		want time.Duration
	}{
		{1 << 19, 5 * time.Minute}, {1 << 20, 5 * time.Minute}, {32 << 20, 10 * time.Minute},
	} {
		var item core.CacheEntry
		item.Blob.Size = tc.size
		if ttl, err := responseTTL(http.Header{}, p, &item, false); err != nil || ttl != p.TTL {
			t.Fatal(ttl, err)
		}
		if ttl, err := responseTTL(http.Header{}, p, &item, true); err != nil || ttl != tc.want {
			t.Fatal(ttl, err)
		}
		for range 20 {
			if ttl, err := responseTTL(http.Header{}, p, &item, true); err != nil || ttl > time.Hour {
				t.Fatal(ttl, err)
			}
		}
	}
	for _, cc := range []string{"no-cache", "max-age=0", "s-maxage=0", "max-age=bad"} {
		var item core.CacheEntry
		responseTTL(http.Header{"Cache-Control": {cc}}, p, &item, false)
		if ttl, err := responseTTL(http.Header{}, p, &item, true); err != nil || ttl != 0 {
			t.Fatal(cc, ttl, err)
		}
	}
	var item core.CacheEntry
	item.Blob.Size = 32 << 20
	responseTTL(http.Header{"Cache-Control": {"max-age=420"}}, p, &item, false)
	if ttl, err := responseTTL(http.Header{"Age": {"20"}}, p, &item, true); err != nil || ttl != 400*time.Second {
		t.Fatal(ttl, err)
	}
}
