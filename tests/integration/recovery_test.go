package integration

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDamagedCacheRecovery(t *testing.T) {
	for _, kind := range []string{"same-size", "missing", "truncated"} {
		t.Run(kind, func(t *testing.T) {
			var calls atomic.Int32
			origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Header.Get("If-None-Match") != "" {
					w.WriteHeader(304)
					return
				}
				w.Header().Set("ETag", `"one"`)
				fmt.Fprint(w, "hello")
			}))
			defer origin.Close()
			dir := t.TempDir()
			h, done := proxy(t, dir, origin.URL, time.Hour)
			defer done()
			get := func() {
				w := request(h, "GET", "pool/test.deb", nil)
				if w.Code != 200 || w.Body.String() != "hello" {
					t.Fatalf("unexpected %d %q", w.Code, w.Body)
				}
			}
			get()
			sum := fmt.Sprintf("%x", sha256.Sum256([]byte("hello")))
			path := filepath.Join(dir, "data", "blobs", "sha256", sum[:2], sum)
			var err error
			switch kind {
			case "same-size":
				err = os.WriteFile(path, []byte("wrong"), 0600)
			case "truncated":
				err = os.Truncate(path, 1)
			case "missing":
				err = os.Remove(path)
			}
			if err != nil {
				t.Fatal(err)
			}
			get()
			get()
			if calls.Load() != 2 {
				t.Fatal(calls.Load())
			}
		})
	}
}

func TestTruncatedUpstreamRetry(t *testing.T) {
	var calls atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1024")
		if calls.Add(1) == 1 {
			fmt.Fprint(w, "short")
			return
		}
		fmt.Fprint(w, strings.Repeat("a", 1024))
	}))
	defer origin.Close()
	h, done := proxy(t, t.TempDir(), origin.URL, time.Hour)
	defer done()
	if w := request(h, "GET", "pool/a", nil); w.Code != 502 || h.Usage() != 0 {
		t.Fatal(w.Code, h.Usage())
	}
	if w := request(h, "GET", "pool/a", nil); w.Code != 200 || w.Body.Len() != 1024 {
		t.Fatal(w.Code)
	}
}

func TestCancellationDoesNotAbortSharedFill(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(started)
		}
		select {
		case <-release:
			fmt.Fprint(w, "complete")
		case <-r.Context().Done():
			t.Error("shared download cancelled")
		}
	}))
	defer origin.Close()
	h, done := proxy(t, t.TempDir(), origin.URL, time.Hour)
	defer done()
	resume := sync.OnceFunc(func() { close(release) })
	defer resume()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	repo := h.Repositories["test"]
	first := make(chan error, 1)
	go func() { _, _, err := h.Engine.Resolve(ctx, repo, "pool/test.deb"); first <- err }()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("fill did not start")
	}
	cancel()
	if err := <-first; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if h.Engine.Maintain(func() {}) {
		t.Fatal("sweep during detached fill")
	}
	resume()
	w := request(h, "GET", "pool/test.deb", nil)
	if w.Code != 200 || w.Body.String() != "complete" || calls.Load() != 1 {
		t.Fatal(w.Code, calls.Load())
	}
}
