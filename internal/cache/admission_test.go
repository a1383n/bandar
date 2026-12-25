package cache

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/a1383n/bandar/internal/core"
)

func TestAdmissionSkipsBlockedRepository(t *testing.T) {
	e := New(nil, nil, 2, time.Minute)
	defer e.Close()
	e.QueueLimit, e.QueueTimeout = 2, time.Minute
	a := make(chan struct{}, 1)
	b := make(chan struct{}, 2)
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, slots := range []chan struct{}{a, b} {
		if pending, err := e.admit(slots); pending != nil || err != nil {
			t.Fatal("unused capacity", err)
		}
	}
	first, err := e.admit(a)
	if first == nil || err != nil {
		t.Fatal("missing first ticket", err)
	}
	second, err := e.admit(b)
	if second == nil || err != nil {
		t.Fatal("missing second ticket", err)
	}
	if _, err := e.admit(b); err != ErrBusy {
		t.Fatal("queue overflow", err)
	}
	e.release(b)
	select {
	case <-second.ready:
	default:
		t.Fatal("blocked behind unrelated repository")
	}
	e.release(a)
	select {
	case <-first.ready:
	default:
		t.Fatal("did not resume")
	}
	e.release(a)
	e.release(b)
	if e.ActiveDownloads() != 0 || len(e.queue) != 0 {
		t.Fatal("leaked reservation")
	}
}

type missingStore struct{ core.MetadataStore }

func (missingStore) Get(context.Context, core.CacheKey) (core.CacheEntry, error) {
	return core.CacheEntry{}, core.ErrNotFound
}

type queuedProtocol struct{ Protocol }

func (queuedProtocol) Policy(core.CacheKey) core.CachePolicy {
	return core.CachePolicy{Mode: core.CacheImmutable}
}

func TestQueueCancellationAndTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := New(nil, missingStore{}, 1, time.Minute)
		e.QueueLimit, e.QueueTimeout = 1, time.Second
		e.reserve(nil)
		repo := Repository{Protocol: queuedProtocol{}}
		resolve := func(ctx context.Context) <-chan error {
			result := make(chan error, 1)
			go func() { _, _, err := e.Resolve(ctx, repo, "same"); result <- err }()
			synctest.Wait()
			return result
		}
		ctx, cancel := context.WithCancel(t.Context())
		first := resolve(ctx)
		second := resolve(t.Context())
		cancel()
		synctest.Wait()
		e.mu.Lock()
		queued := len(e.queue)
		e.mu.Unlock()
		if !errors.Is(<-first, context.Canceled) || queued != 1 || e.Stats.Coalesced.Load() != 1 {
			t.Fatal("shared wait canceled")
		}
		if err := <-second; err != ErrBusy {
			t.Fatal("timeout", err)
		}
		ctx, cancel = context.WithCancel(t.Context())
		last := resolve(ctx)
		cancel()
		synctest.Wait()
		if !errors.Is(<-last, context.Canceled) || len(e.queue) != 0 || len(e.flights) != 0 {
			t.Fatal("abandoned work")
		}
		if err := e.Bypass(t.Context(), repo, http.MethodGet, "search", 1, nil); err != ErrBusy {
			t.Fatal("bypass timeout", err)
		}
		pending := resolve(t.Context())
		e.Close()
		if !errors.Is(<-pending, context.Canceled) || len(e.queue) != 0 {
			t.Fatal("shutdown")
		}
		e.release(nil)
	})
}
