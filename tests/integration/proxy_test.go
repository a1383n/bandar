package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/a1383n/bandar/internal/cache"
	"github.com/a1383n/bandar/internal/core"
	"github.com/a1383n/bandar/internal/gateway"
	"github.com/a1383n/bandar/internal/protocols/apt"
	"github.com/a1383n/bandar/internal/storage/filesystem"
	"github.com/a1383n/bandar/internal/storage/sqlite"
	"github.com/a1383n/bandar/internal/upstream"
)

func proxy(t testing.TB, dir, origin string, ttl time.Duration) (*gateway.Handler, func()) {
	t.Helper()
	return proxyWithLimit(t, dir, origin, ttl, 10<<20)
}

func proxyWithLimit(t testing.TB, dir, origin string, ttl time.Duration, limit int64) (*gateway.Handler, func()) {
	t.Helper()
	dir = filepath.Join(dir, "data")
	blobs, err := filesystem.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = blobs.SetLimits(limit, 100<<20); err != nil {
		t.Fatal(err)
	}
	metadata, err := sqlite.Open(context.Background(), filepath.Join(dir, "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(origin)
	if err != nil {
		t.Fatal(err)
	}
	client := upstream.Client(true, 4)
	e := cache.New(blobs, metadata, 4, time.Second*5)
	e.QueueLimit = 256
	e.QueueTimeout = 10 * time.Second
	repo := cache.Repository{Identity: "test " + origin, Origin: u, Client: client, Protocol: apt.Adapter{MetadataTTL: ttl}}
	h := &gateway.Handler{Engine: e, Repositories: map[string]cache.Repository{"test": repo}, Usage: blobs.Usage, MaxArtifactBytes: limit}
	return h, func() {
		e.Close()
		client.CloseIdleConnections()
		if err := metadata.Close(); err != nil {
			t.Error(err)
		}
	}
}

func request(h http.Handler, method, path string, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/repositories/test/"+path, nil)
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestCoalescesAndPersists(t *testing.T) {
	var calls atomic.Int64
	started := make(chan struct{})
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-release
		w.Header().Set("ETag", `"first"`)
		fmt.Fprint(w, "artifact")
	}))
	defer upstream.Close()
	dir := t.TempDir()
	h, closeProxy := proxy(t, dir, upstream.URL, time.Minute)
	var wg sync.WaitGroup
	const count = 12
	wg.Add(count)
	for range count {
		go func() {
			defer wg.Done()
			w := request(h, http.MethodGet, "pool/pkg.deb", nil)
			if w.Code != 200 || w.Body.String() != "artifact" {
				t.Errorf("GET returned %d %q", w.Code, w.Body.String())
			}
		}()
	}
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		close(release)
		wg.Wait()
		closeProxy()
		t.Fatal("no upstream request")
	}
	close(release)
	wg.Wait()
	if calls.Load() != 1 {
		t.Errorf("upstream requests = %d", calls.Load())
	}
	closeProxy()
	upstream.Close()
	h, closeProxy = proxy(t, dir, upstream.URL, time.Minute)
	defer closeProxy()
	if w := request(h, http.MethodGet, "pool/pkg.deb", map[string]string{"Range": "bytes=1-3"}); w.Code != 206 || w.Body.String() != "rti" {
		t.Fatalf("range returned %d %q", w.Code, w.Body.String())
	}
	if w := request(h, http.MethodHead, "pool/pkg.deb", nil); w.Code != 200 || w.Body.Len() != 0 || w.Header().Get("Content-Length") != "8" {
		t.Fatalf("HEAD returned %d %v", w.Code, w.Header())
	}
	if w := request(h, http.MethodGet, "pool/pkg.deb", map[string]string{"If-None-Match": `"first"`}); w.Code != 304 {
		t.Fatalf("conditional returned %d", w.Code)
	}
	entry, _, err := h.Engine.Resolve(t.Context(), h.Repositories["test"], "pool/pkg.deb")
	if err != nil || entry.Downloads != count || entry.LastDownload == 0 {
		t.Fatalf("recorded %d full downloads, want %d: %v", entry.Downloads, count, err)
	}
}

func TestAPTValidationAndUpstreamFailures(t *testing.T) {
	var missing atomic.Int64
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/Release"):
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("ETag", `"release"`)
			if r.Header.Get("If-None-Match") == `"release"` {
				w.WriteHeader(304)
				return
			}
			fmt.Fprintf(w, "Valid-Until: %s\n", time.Now().Add(time.Hour).UTC().Format(time.RFC1123))
		case strings.Contains(r.URL.Path, "by-hash"):
			io.WriteString(w, "index")
		case strings.HasSuffix(r.URL.Path, "/short.deb"):
			w.Header().Set("Content-Length", "99")
			io.WriteString(w, "short")
		case strings.HasSuffix(r.URL.Path, "/redirect.deb"):
			http.Redirect(w, r, "https://example.com/artifact", http.StatusFound)
		default:
			missing.Add(1)
			w.WriteHeader(404)
		}
	}))
	defer fixture.Close()
	h, done := proxy(t, t.TempDir(), fixture.URL, time.Minute)
	defer done()
	good := fmt.Sprintf("%x", sha256.Sum256([]byte("index")))
	bad := strings.Repeat("0", 64)
	for _, tc := range []struct {
		path   string
		status int
	}{
		{"dists/stable/Release", 200}, {"dists/stable/Release", 200},
		{"dists/stable/main/binary-amd64/by-hash/SHA256/" + good, 200},
		{"dists/stable/main/binary-amd64/by-hash/SHA256/" + bad, 502},
		{"pool/short.deb", 502}, {"pool/redirect.deb", 502},
		{"pool/absent.deb", 404}, {"pool/absent.deb", 404}, {"pool/%2e%2e/bad", 400},
	} {
		if w := request(h, http.MethodGet, tc.path, nil); w.Code != tc.status {
			t.Errorf("%s returned %d, want %d", tc.path, w.Code, tc.status)
		}
	}
	if missing.Load() != 1 {
		t.Errorf("negative lookup count=%d", missing.Load())
	}
	if h.Engine.Stats.Revalidations.Load() != 1 {
		t.Error("expected conditional revalidation")
	}
}

func BenchmarkCacheHit(b *testing.B) {
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "artifact") }))
	defer fixture.Close()
	h, done := proxy(b, b.TempDir(), fixture.URL, time.Minute)
	defer done()
	if w := request(h, http.MethodGet, "pool/pkg.deb", nil); w.Code != 200 {
		b.Fatal(w.Code)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		request(h, http.MethodGet, "pool/pkg.deb", nil)
	}
}

func TestSweepPreservesSharedReferences(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	blobs, err := filesystem.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	metadata, err := sqlite.Open(ctx, filepath.Join(dir, "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer metadata.Close()
	shared, err := blobs.Put(ctx, strings.NewReader("shared"), nil)
	if err != nil {
		t.Fatal(err)
	}
	orphan, err := blobs.Put(ctx, strings.NewReader("orphan"), nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for _, entry := range []core.CacheEntry{
		{Key: core.CacheKey{Repository: "a", Path: "pool/old"}, Blob: shared, ExpireAt: now.Add(-time.Hour)},
		{Key: core.CacheKey{Repository: "b", Path: "pool/live"}, Blob: shared, ExpireAt: now.Add(time.Hour)},
	} {
		if err := metadata.Put(ctx, entry); err != nil {
			t.Fatal(err)
		}
	}
	if err = metadata.PruneExpired(ctx, now, 0, 0); err != nil {
		t.Fatal(err)
	}
	count, err := blobs.SweepOrphans(func(value string) (bool, error) { return metadata.Referenced(ctx, value) })
	if err != nil || count != 1 {
		t.Fatalf("removed %d: %v", count, err)
	}
	if _, err = blobs.Open(ctx, orphan.Digest); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("orphan: %v", err)
	}
	f, err := blobs.Open(ctx, shared.Digest)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func TestNotModifiedCannotExtendSignedExpiry(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join(t.TempDir(), "data")
	blobs, err := filesystem.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	metadata, err := sqlite.Open(ctx, filepath.Join(dir, "metadata.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer metadata.Close()
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") != `"release"` {
			t.Error("missing validator")
		}
		w.Header().Set("Cache-Control", "max-age=7200")
		w.WriteHeader(http.StatusNotModified)
	}))
	defer fixture.Close()
	u, err := url.Parse(fixture.URL)
	if err != nil {
		t.Fatal(err)
	}
	repo := cache.Repository{Identity: "test", Origin: u, Client: fixture.Client(), Protocol: apt.Adapter{MetadataTTL: time.Hour}}
	expiry := time.Now().Add(-time.Hour)
	key := core.CacheKey{Repository: repo.Identity, Path: "dists/stable/Release"}
	entry := core.CacheEntry{Key: key, Status: 200, ETag: `"release"`, SignedUntil: expiry, ExpireAt: expiry}
	if err = metadata.Put(ctx, entry); err != nil {
		t.Fatal(err)
	}
	engine := cache.New(blobs, metadata, 1, time.Second)
	defer engine.Close()
	if _, _, err = engine.Resolve(ctx, repo, key.Path); err == nil {
		t.Fatal("served expired Release after 304")
	}
	actual, err := metadata.Get(ctx, key)
	if err != nil || !actual.ExpireAt.Equal(expiry) {
		t.Fatalf("updated expiry: %+v, %v", actual, err)
	}
}

func TestBypassDoesNotPopulateCache(t *testing.T) {
	var calls atomic.Int64
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Length", "5")
		io.WriteString(w, "trace")
	}))
	defer fixture.Close()
	h, done := proxy(t, t.TempDir(), fixture.URL, time.Minute)
	defer done()
	for range 2 {
		w := request(h, http.MethodGet, "project/trace/fixture", nil)
		if w.Code != 200 || w.Body.String() != "trace" || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("bypass returned %d %q", w.Code, w.Body.String())
		}
	}
	if calls.Load() != 2 || h.Usage() != 0 {
		t.Fatal("bypass populated cache")
	}
}

func TestHTTPAccessLog(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "artifact")
	}))
	defer origin.Close()
	h, cleanup := proxy(t, t.TempDir(), origin.URL, time.Minute)
	defer cleanup()
	send := func(path string) {
		r := httptest.NewRequest(http.MethodGet, path, nil)
		r.Header.Set("Authorization", "Bearer sensitive-token")
		r.Header.Set("Cookie", "session=private-cookie")
		r.RemoteAddr = "192.0.2.99:4567"
		r.Host = "mirror.example:8088"
		h.ServeHTTP(httptest.NewRecorder(), r)
	}
	send("/repositories/test/pool/example.deb")
	if logs.Len() != 0 {
		t.Fatalf("access log emitted while disabled: %s", &logs)
	}
	h.AccessLog = true
	for _, path := range []string{"/healthz", "/readyz", "/metrics", "/repositories/test/pool/example.deb", "/repositories/test/pool/new.deb", "/repositories/test/pool/new.deb?secret-query=yes"} {
		send(path)
	}
	raw := logs.String()
	for _, secret := range []string{"sensitive-token", "private-cookie", "192.0.2.99", "secret-query"} {
		if strings.Contains(raw, secret) {
			t.Fatalf("access log contains %q", secret)
		}
	}
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected three access records, got %s", raw)
	}
	for i, want := range []struct {
		status             int
		result, path, repo string
	}{
		{200, "hit", "/repositories/test/pool/example.deb", "test"},
		{200, "miss", "/repositories/test/pool/new.deb", "test"},
		{400, "none", "/repositories/test/pool/new.deb", ""},
	} {
		var record struct {
			Method, Host, Path, Repository string
			Status                         int      `json:"status"`
			Duration                       *float64 `json:"duration_ms"`
			Result                         string   `json:"cache_result"`
		}
		if err := json.Unmarshal([]byte(lines[i]), &record); err != nil || record.Duration == nil || *record.Duration < 0 || record.Status != want.status || record.Result != want.result {
			t.Fatalf("unexpected access record %s: %v", lines[i], err)
		}
		if record.Method != "GET" || record.Host != "mirror.example:8088" || record.Path != want.path || record.Repository != want.repo {
			t.Errorf("unexpected routing fields: %s", lines[i])
		}
	}

	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	logs.Reset()
	repo := h.Repositories["test"]
	repo.Host, repo.Path = "mirror.example", "/docker/"
	h.Repositories["test"] = repo
	send("/docker/pool/example.deb")
	line := logs.String()
	for _, field := range []string{"method=GET", "host=mirror.example:8088", "path=/docker/pool/example.deb", "repository=test", "status=200", "cache_result=hit"} {
		if !strings.Contains(line, field) {
			t.Errorf("missing %s in %s", field, line)
		}
	}
	if strings.Contains(line, "sensitive-token") || strings.Contains(line, "private-cookie") || strings.Contains(line, "192.0.2.99") {
		t.Fatal("private fields in text log")
	}

	logs.Reset()
	send("/docker/pool/" + strings.Repeat("x", 4096) + "?secret-query=yes")
	if !strings.Contains(logs.String(), "path=[omitted]") || strings.Contains(logs.String(), "secret-query") {
		t.Fatal("oversized request path or query logged")
	}
}

func TestOfflineRevalidationPolicy(t *testing.T) {
	var status atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=0")
		if r.URL.Path == "/pool/restricted" {
			w.Header().Set("Cache-Control", "max-age=0, must-revalidate")
		}
		w.WriteHeader(int(status.Load()))
		io.WriteString(w, "cached")
	}))
	defer origin.Close()
	h, stop := proxy(t, t.TempDir(), origin.URL, time.Minute)
	defer stop()
	repo := h.Repositories["test"]
	repo.OfflineGrace = 720 * time.Hour
	h.Repositories["test"] = repo
	for _, path := range []string{"pool/allowed", "pool/restricted"} {
		for _, tc := range []struct{ upstream, want int }{{200, 200}, {500, 502}, {403, 502}, {404, 404}} {
			status.Store(int32(tc.upstream))
			w := request(h, "GET", path, nil)
			if path == "pool/allowed" && tc.upstream == 500 {
				if w.Code != 200 || w.Body.String() != "cached" || w.Header().Get("Cache-Status") == "" {
					t.Fatal(w)
				}
			} else if w.Code != tc.want || w.Header().Get("Cache-Status") != "" {
				t.Fatal(path, tc, w)
			}
		}
	}
}
