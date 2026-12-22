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
