package main

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/a1383n/bandar/internal/cache"
	"github.com/a1383n/bandar/internal/config"
)

func TestRegistryMetadataLimits(t *testing.T) {
	cfg := config.Config{Downloads: 4, Repositories: []config.Repository{{Name: "one", Type: "npm", Upstream: "https://example.org"}}}
	var identity string
	for _, tc := range []struct {
		kind        string
		limit, want int64
	}{
		{"npm", 0, 64 << 20}, {"npm", 64 << 20, 64 << 20}, {"npm", 8 << 20, 8 << 20}, {"composer", 0, 16 << 20},
	} {
		cfg.Repositories[0].Type = tc.kind
		cfg.Repositories[0].MaxMetadataBytes = tc.limit
		repos, err := configureRepositories(cfg)
		if err != nil {
			t.Fatal(err)
		}
		repo := repos["one"]
		if got := repo.Protocol.(interface{ MetadataLimit() int64 }).MetadataLimit(); got != tc.want {
			t.Fatalf("limit %d, want %d", got, tc.want)
		}
		if identity == "" {
			identity = repo.Identity
		}
		if (repo.Identity == identity) != (tc.want == 64<<20) {
			t.Fatal("unexpected cache identity")
		}
	}
}

func TestAlpineIdentity(t *testing.T) {
	cfg := config.Config{Downloads: 4, Repositories: []config.Repository{{Name: "one", Type: "alpine", Upstream: "https://example.org/alpine", MetadataTTL: time.Minute}, {Name: "two", Type: "alpine", Upstream: "https://example.org/alpine", MetadataTTL: time.Minute}}}
	repos, err := configureRepositories(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if repos["one"].Protocol.Name() != "alpine" || repos["one"].Identity == repos["two"].Identity {
		t.Fatal("repository isolation")
	}
	cfg.Repositories[0].Path = "/linux/"
	cfg.Repositories[0].Host = "mirror.example"
	moved, err := configureRepositories(cfg)
	if err != nil || moved["one"].Path != "/linux/" || moved["one"].Host != "mirror.example" || moved["one"].Identity != repos["one"].Identity {
		t.Fatal("public route must preserve repository identity", err)
	}
	cfg.Repositories[0].Type = "apt"
	other, err := configureRepositories(cfg)
	if err != nil || repos["one"].Identity == other["one"].Identity {
		t.Fatal("protocol isolation", err)
	}
}

func TestPrefetchSchedule(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		cfg := config.Config{Repositories: []config.Repository{{Name: "a", Prefetch: []string{"pool/example"}, RefreshInterval: time.Minute}}}
		repos := map[string]cache.Repository{"a": {Identity: "origin"}}
		var calls atomic.Int32
		go prefetch(ctx, cfg, repos, func(_ context.Context, r cache.Repository, path string) error {
			if r.Identity != "origin" || path != "pool/example" {
				t.Error("wrong prefetch target")
			}
			calls.Add(1)
			return nil
		})
		synctest.Wait()
		if calls.Load() != 1 {
			t.Fatal(calls.Load())
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if calls.Load() != 2 {
			t.Fatal(calls.Load())
		}
		cancel()
		synctest.Wait()
		time.Sleep(time.Minute)
		if calls.Load() != 2 {
			t.Fatal("refresh after shutdown")
		}
	})
}

func TestRepositoryDownloads(t *testing.T) {
	for _, tc := range []struct{ global, local, want int }{{32, 0, 16}, {8, 0, 8}, {32, 24, 24}, {8, 12, 8}} {
		repos, err := configureRepositories(config.Config{Downloads: tc.global, Repositories: []config.Repository{{Name: "test", Type: "composer", Upstream: "https://example.org", Downloads: tc.local}}})
		if err != nil || cap(repos["test"].Slots) != tc.want {
			t.Fatalf("%+v: slots=%d err=%v", tc, cap(repos["test"].Slots), err)
		}
	}
}
