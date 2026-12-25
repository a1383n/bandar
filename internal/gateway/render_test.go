package gateway

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/a1383n/bandar/internal/cache"
)

func TestRenderQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := Handler{Engine: &cache.Engine{QueueLimit: 1, QueueTimeout: time.Second}}
		for range 4 {
			if !h.acquireRender(t.Context()) {
				t.Fatal("unused slot")
			}
		}
		ready := make(chan bool, 1)
		go func() { ready <- h.acquireRender(t.Context()) }()
		synctest.Wait()
		if h.acquireRender(t.Context()) {
			t.Fatal("queue overflow")
		}
		<-h.renderSlots
		if !<-ready {
			t.Fatal("waiter did not resume")
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if h.acquireRender(ctx) {
			t.Fatal("canceled")
		}
		start := time.Now()
		if h.acquireRender(t.Context()) || time.Since(start) != time.Second || h.renderWaiting.Load() != 0 {
			t.Fatal("timeout")
		}
	})
}
