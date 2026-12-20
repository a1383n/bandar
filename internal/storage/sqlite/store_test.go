package sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/a1383n/bandar/internal/core"
)

func BenchmarkMetadataLookup(b *testing.B) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(b.TempDir(), "metadata.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer store.Close()
	key := core.CacheKey{Repository: "debian", Path: "pool/package.deb"}
	if err = store.Put(ctx, core.CacheEntry{Key: key}); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, err = store.Get(ctx, key); err != nil {
			b.Fatal(err)
		}
	}
}
