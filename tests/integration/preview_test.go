package integration

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/a1383n/bandar/internal/cache"
	"github.com/a1383n/bandar/internal/protocols/oci"
)

func TestConcurrentTagRollover(t *testing.T) {
	var calls atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		if n == 1 {
			w.Header().Set("Cache-Control", "max-age=0")
		} else if r.Header.Get("If-None-Match") != `"1"` {
			t.Error("missing previous ETag")
		}
		w.Header().Set("Content-Type", "application/vnd.oci.image.index.v1+json")
		w.Header().Set("ETag", fmt.Sprintf(`"%d"`, n))
		body := fmt.Sprintf(`{"schemaVersion":2,"manifests":[],"generation":%d}`, n)
		w.Header().Set("Docker-Content-Digest", fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(body))))
		fmt.Fprint(w, body)
	}))
	defer origin.Close()
	h, done := proxy(t, t.TempDir(), origin.URL, time.Minute)
	defer done()
	repo := h.Repositories["test"]
	repo.Protocol = oci.Adapter{MetadataTTL: time.Minute}
	repo.Host = "docker.example"
	h.Repositories["test"] = repo
	other := repo
	other.Identity = "second"
	other.Host = "other.example"
	h.Repositories["other"] = other
	get := func(host string, status int, version string) {
		r := httptest.NewRequest("GET", "http://"+host+"/v2/team/repo/manifests/stable", nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status || w.Header().Get("ETag") != version {
			t.Errorf("unexpected %d %v", w.Code, w.Header())
		}
	}
	get("unknown.example", 400, "")
	get("docker.example:5000", 200, `"1"`)
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() { get("docker.example", 200, `"2"`) })
	}
	wg.Wait()
	if calls.Load() != 2 {
		t.Fatal(calls.Load())
	}
}

func TestControls(t *testing.T) {
	var calls atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "limit") {
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(429)
			return
		}
		fmt.Fprint(w, calls.Add(1))
	}))
	defer origin.Close()
	h, done := proxy(t, t.TempDir(), origin.URL, time.Minute)
	defer done()
	repo := h.Repositories["test"]
	repo.Metrics = new(cache.RepositoryMetrics)
	h.Repositories["test"] = repo
	h.AdminToken = strings.Repeat("k", 32)
	const path = "dists/stable/main/Packages"
	get := func(expected string) {
		if w := request(h, "GET", path, nil); w.Body.String() != expected {
			t.Fatal(w.Body.String())
		}
	}
	control := func(action string, authorized bool, status int) {
		method, target := "POST", "/admin/"+action+"?repo=test&path="+path
		if action == "" {
			method, target = "GET", "/admin/"
		}
		r := httptest.NewRequest(method, target, nil)
		r.RemoteAddr = "127.0.0.1:12345"
		if authorized {
			r.SetBasicAuth("admin", h.AdminToken)
		}
		r.Header.Set("X-Bandar-Admin", "1")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status || action == "" && !strings.Contains(w.Body.String(), "<td>test") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	get("1")
	control("refresh", false, 401)
	get("1")
	control("refresh", true, 204)
	get("2")
	release, ok := h.Engine.ReadLease()
	if !ok {
		t.Fatal("lease")
	}
	control("invalidate", true, 503)
	release()
	control("invalidate", true, 204)
	get("3")
	control("", true, 200)
	if repo.Metrics.Hits.Load() != 2 {
		t.Fatal("wrong metrics")
	}
	if w := request(h, "GET", "pool/limit", nil); w.Code != 429 || w.Header().Get("Retry-After") != "60" {
		t.Fatal(w.Code, w.Header())
	}
}

func TestImmutableOutageRecovery(t *testing.T) {
	var mode atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=0")
		switch mode.Load() {
		case 1:
			w.WriteHeader(500)
		case 2:
			fmt.Fprint(w, "corrupt")
		default:
			fmt.Fprint(w, "ok")
		}
	}))
	defer origin.Close()
	h, done := proxy(t, t.TempDir(), origin.URL, time.Minute)
	defer done()
	repo := h.Repositories["test"]
	repo.StaleIfError = time.Hour
	h.Repositories["test"] = repo
	path := fmt.Sprintf("dists/stable/by-hash/SHA256/%x", sha256.Sum256([]byte("ok")))
	for _, tc := range []struct {
		mode   int32
		status int
		stale  bool
	}{{0, 200, false}, {1, 200, true}, {2, 502, false}, {0, 200, false}} {
		mode.Store(tc.mode)
		w := request(h, "GET", path, nil)
		if w.Code != tc.status || (w.Header().Get("Cache-Status") != "") != tc.stale || w.Code == 200 && w.Body.String() != "ok" {
			t.Fatal(w.Code, w.Body, w.Header())
		}
	}
}

func TestManagementBoundary(t *testing.T) {
	h, done := proxy(t, t.TempDir(), "https://example.invalid", time.Minute)
	defer done()
	token := strings.Repeat("x", 32)
	for _, tc := range []struct {
		peer, secret, target string
		header               bool
		status               int
	}{
		{"127.0.0.1:1", "", "pool/a", true, 404},
		{"192.0.2.3:1", token, "pool/a", true, 404},
		{"127.0.0.1:1", token, "pool/a", false, 400},
		{"127.0.0.1:1", token, "pool/../a", true, 400},
	} {
		h.AdminToken = tc.secret
		r := httptest.NewRequest("POST", "/admin/invalidate?repo=test&path="+tc.target, nil)
		r.SetBasicAuth("admin", token)
		r.RemoteAddr = tc.peer
		if tc.header {
			r.Header.Set("X-Bandar-Admin", "1")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Errorf("got %d want %d", w.Code, tc.status)
		}
	}
}

func TestForwardedAdminRequestDenied(t *testing.T) {
	h, done := proxy(t, t.TempDir(), "https://example.invalid", time.Minute)
	defer done()
	h.AdminToken = strings.Repeat("x", 32)
	for _, header := range []string{"Forwarded", "X-Forwarded-For"} {
		r := httptest.NewRequest("GET", "/admin/", nil)
		r.RemoteAddr = "127.0.0.1:8888"
		r.Header.Set(header, "192.0.2.1")
		r.SetBasicAuth("admin", h.AdminToken)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 404 {
			t.Fatal(w.Code)
		}
	}
}

func TestRepositoryTrafficMetrics(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/pool/missing" {
			w.WriteHeader(404)
			return
		}
		fmt.Fprint(w, "abcdef")
	}))
	defer origin.Close()
	h, done := proxy(t, t.TempDir(), origin.URL, time.Minute)
	defer done()
	repo := h.Repositories["test"]
	repo.Metrics = new(cache.RepositoryMetrics)
	h.Repositories["test"] = repo
	request(h, "GET", "pool/file", nil)
	request(h, "GET", "pool/file", map[string]string{"Range": "bytes=1-2"})
	request(h, "HEAD", "pool/file", nil)
	for range 2 {
		request(h, "GET", "pool/missing", nil)
	}
	m := repo.Metrics
	if m.Served.Load() != 8 || m.Downloaded.Load() != 6 || m.Saved.Load() != 2 || m.Negative.Load() != 1 || m.LastSuccess.Load() == 0 {
		t.Fatal("incorrect transfer or lookup accounting")
	}
}
