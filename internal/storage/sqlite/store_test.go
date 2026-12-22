package sqlite

import (
	"context"
	"path/filepath"
	"strings"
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

func TestReopenVersionOne(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "cache.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	key := core.CacheKey{Repository: "apt", Path: "pool/pkg.deb"}
	entry := core.CacheEntry{Key: key, Status: 200}
	entry.Blob.Digest = core.Digest{Algorithm: "sha256", Value: strings.Repeat("a", 64)}
	if err = s.Put(ctx, entry); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.ExecContext(ctx, "DROP INDEX cache_entries_digest; PRAGMA user_version=1"); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		s, err = Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		got, err := s.Get(ctx, key)
		if err != nil || got != entry {
			t.Fatal("lost row", got, err)
		}
		var version int
		if err = s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil || version != 2 {
			t.Fatal(version, err)
		}
		var count int
		if err = s.db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='index' AND name='cache_entries_digest'").Scan(&count); err != nil || count != 1 {
			t.Fatal("index not restored", err)
		}
		if err = s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
