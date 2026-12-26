package integration

import (
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/a1383n/bandar/internal/cache"
	"github.com/a1383n/bandar/internal/protocols/composer"
	"github.com/a1383n/bandar/internal/protocols/npm"
	"github.com/a1383n/bandar/internal/protocols/registry"
)

func TestRegistryRoutingAndIntegrity(t *testing.T) {
	var gets, downloads atomic.Int32
	var broken atomic.Bool
	broken.Store(true)
	data := "archive"
	sum := sha512.Sum512([]byte(data))
	sri := "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=600")
		switch r.URL.Path {
		case "/@scope/pkg":
			gets.Add(1)
			fmt.Fprintf(w, `{"name":"@scope/pkg","versions":{"1":{"dist":{"integrity":%q,"tarball":"http://%s/pkg.tgz"}}}}`, sri, r.Host)
		case "/pkg.tgz":
			downloads.Add(1)
			if broken.Load() {
				io.WriteString(w, "bad")
			} else {
				io.WriteString(w, data)
			}
		case "/-/v1/search":
			if r.URL.Query().Get("text") != "pkg" {
				t.Error("missing query")
			}
			io.WriteString(w, "{}")
		default:
			http.NotFound(w, r)
		}
	}))
	defer origin.Close()
	h, closeProxy := proxy(t, t.TempDir(), origin.URL, time.Minute)
	defer closeProxy()
	repo := h.Repositories["test"]
	repo.Client.Transport = registry.PublicTransport{RoundTripper: repo.Client.Transport}
	repo.Protocol = registry.Adapter{Format: npm.Format{}, Origin: repo.Origin, TTL: time.Minute}
	repo.Host = "npm.example.org"
	h.Repositories["test"] = repo
	get := func(path string) (int, string) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w.Code, w.Body.String()
	}
	link := func(path, base string) string {
		t.Helper()
		status, body := get(path)
		var obj struct {
			Versions map[string]struct {
				Dist struct{ Tarball, Integrity string }
			}
		}
		if status != 200 || json.Unmarshal([]byte(body), &obj) != nil {
			t.Fatalf("%d %s", status, body)
		}
		d := obj.Versions["1"].Dist
		if !strings.HasPrefix(d.Tarball, base) || d.Integrity != sri {
			t.Fatal(d)
		}
		return d.Tarball
	}
	base := "http://127.0.0.1/repositories/test/"
	host := "https://npm.example.org/"
	archive := link(base+"@scope%2fpkg", base)
	domain := link(host+"@scope/pkg", host)
	if gets.Load() != 1 {
		t.Fatal("metadata not shared")
	}
	if code, _ := get(archive); code != 502 {
		t.Fatalf("bad digest %d", code)
	}
	broken.Store(false)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			if code, body := get([]string{archive, domain}[i%2]); code != 200 || body != data {
				t.Errorf("%d %s", code, body)
			}
		})
	}
	wg.Wait()
	if downloads.Load() != 2 {
		t.Fatalf("downloads %d", downloads.Load())
	}
	for _, path := range []string{"http://untrusted.invalid/repositories/test/@scope/pkg", base + "@scope%252fpkg", base + "@scope/pkg?text=bad", base + "-/v1/search?url=x", base + "-/v1/search?text=a&text=b"} {
		if status, _ := get(path); status < 400 {
			t.Errorf("accepted %s", path)
		}
	}
	if code, body := get(base + "-/v1/search?text=pkg"); code != 200 || body != "{}" {
		t.Fatalf("search %d %s", code, body)
	}
	repo.Path = "/packages/js/"
	h.Repositories["test"] = repo
	custom := host + "packages/js/"
	if code, body := get(link(custom+"@scope%2fpkg", custom)); code != 200 || body != data {
		t.Fatalf("custom archive %d %s", code, body)
	}
	if gets.Load() != 1 || downloads.Load() != 2 {
		t.Fatal("mount changed cache identity")
	}
	for _, target := range []string{base + "@scope/pkg", host + "@scope/pkg", "http://localhost/packages/js/@scope/pkg"} {
		if code, _ := get(target); code < 400 {
			t.Errorf("unexpected alias %s", target)
		}
	}
	repo.Path = ""
	repo.PublicURL = "https://public.example.org/js/"
	h.Repositories["test"] = repo
	link(host+"@scope/pkg", repo.PublicURL)
	u, _ := url.Parse(archive)
	if code, _ := get(strings.Replace(archive, u.Path, u.Path+"x", 1)); code < 400 {
		t.Fatal("accepted altered link")
	}
	origin.Close()
	if code, body := get(archive); code != 200 || body != data {
		t.Fatal("warm cache required origin")
	}
}

func TestRegistryStale(t *testing.T) {
	var offline atomic.Bool
	sum := sha512.Sum512([]byte("ok"))
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if offline.Load() {
			w.WriteHeader(500)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=0")
		if r.URL.Path == "/pkg" {
			fmt.Fprintf(w, `{"name":"pkg","versions":{"1":{"dist":{"integrity":"sha512-%s","tarball":"/file.tgz"}}}}`, base64.StdEncoding.EncodeToString(sum[:]))
			return
		}
		io.WriteString(w, "ok")
	}))
	defer origin.Close()
	h, stop := proxy(t, t.TempDir(), origin.URL, time.Minute)
	defer stop()
	repo := h.Repositories["test"]
	repo.Protocol = registry.Adapter{Format: npm.Format{}, Origin: repo.Origin, TTL: time.Minute}
	repo.StaleIfError = time.Hour
	h.Repositories["test"] = repo
	fetch := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		return w
	}
	meta := "http://localhost/repositories/test/pkg"
	raw := fetch(meta)
	_, tail, _ := strings.Cut(raw.Body.String(), `"tarball":"`)
	link, _, _ := strings.Cut(tail, `"`)
	if link == "" || fetch(link).Body.String() != "ok" {
		t.Fatal(raw.Body.String())
	}
	offline.Store(true)
	if w := fetch(link); w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || w.Body.String() != "ok" {
		t.Fatal(w)
	}
	if w := fetch(meta); w.Code != 502 {
		t.Fatal("served stale metadata")
	}
}

func BenchmarkRegistryRender(b *testing.B) {
	a := registry.Adapter{Format: npm.Format{}}
	doc := []byte(`{"name":"pkg","versions":{"1":{"dist":{"tarball":"https://example.org/a.tgz"}}}}`)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := a.Render("pkg", doc, "https://registry.example.org/"); err != nil {
			b.Fatal(err)
		}
	}
}

func TestComposerBurst(t *testing.T) {
	var calls, active, peak atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		n := active.Add(1)
		defer active.Add(-1)
		for old := peak.Load(); old < n && !peak.CompareAndSwap(old, n); old = peak.Load() {
		}
		pkg := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/p2/"), ".json")
		fmt.Fprintf(w, `{"packages":{%q:[]}}`, pkg)
	}))
	defer origin.Close()
	h, done := proxy(t, t.TempDir(), origin.URL, time.Minute)
	defer done()
	repo := h.Repositories["test"]
	repo.Protocol = registry.Adapter{Format: composer.Format{}, Origin: repo.Origin, TTL: time.Minute}
	repo.PublicURL = "https://mirror.example.org/"
	repo.Slots = make(chan struct{}, 2)
	h.Repositories["test"] = repo
	for range 2 {
		var group sync.WaitGroup
		gate := make(chan struct{})
		for i := range 12 {
			group.Go(func() {
				<-gate
				pkg := fmt.Sprintf("vendor/pkg%d", i)
				w := request(h, "GET", "p2/"+pkg+".json", nil)
				if w.Code != 200 || !strings.Contains(w.Body.String(), pkg) {
					t.Errorf("%s: %d %s", pkg, w.Code, w.Body.String())
				}
			})
		}
		close(gate)
		group.Wait()
		if calls.Load() != 12 || peak.Load() > 2 {
			t.Fatalf("calls=%d peak=%d", calls.Load(), peak.Load())
		}
	}
}

func TestNPMFetchFailureLog(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	defer slog.SetDefault(previous)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/private-package":
			io.WriteString(w, `{"name":"private-package","versions":{"1":{"dist":{"tarball":"secret-url","integrity":"sha512-secret"}}}}`)
		case "/redirect":
			http.Redirect(w, r, "https://other.invalid/private?token=secret", 302)
		default:
			http.Error(w, "secret", 500)
		}
	}))
	defer origin.Close()
	h, cleanup := proxy(t, t.TempDir(), origin.URL, time.Minute)
	defer cleanup()
	repo := h.Repositories["test"]
	repo.Protocol = registry.Adapter{Format: npm.Format{}, Origin: repo.Origin, TTL: time.Minute}
	h.Repositories["npm"] = repo
	for path, reason := range map[string]string{
		"private-package": "malformed dist.integrity digest",
		"redirect":        "upstream redirect violates origin policy",
		"offline":         "upstream temporarily unavailable: HTTP 500",
	} {
		logs.Reset()
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "http://127.0.0.1/repositories/npm/"+path, nil)
		r.Header.Set("Authorization", "Bearer secret")
		h.ServeHTTP(w, r)
		if w.Code != 502 || w.Body.String() != "repository resource unavailable\n" {
			t.Fatalf("response: %d %s", w.Code, w.Body.String())
		}
		var record struct{ Msg, Repository, Error string }
		if json.Unmarshal(logs.Bytes(), &record) != nil || record.Msg != "repository fetch failed" || record.Repository != "npm" || !strings.Contains(record.Error, reason) {
			t.Fatalf("expected %q in sanitized log, got %s", reason, &logs)
		}
		for _, private := range []string{"secret", "private-package", origin.URL} {
			if strings.Contains(logs.String(), private) {
				t.Fatalf("fetch log exposed %q", private)
			}
		}
	}
}

func TestLargeNPMMetadata(t *testing.T) {
	var calls atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		padding := strings.Repeat(" ", 64<<10)
		for range 256 {
			io.WriteString(w, padding)
		}
		io.WriteString(w, `{"name":"large","versions":{}}`)
	}))
	defer origin.Close()
	h, cleanup := proxyWithLimit(t, t.TempDir(), origin.URL, time.Minute, 40<<20)
	defer cleanup()
	repo := h.Repositories["test"]
	repo.Protocol = registry.Adapter{Format: npm.Format{}, Origin: repo.Origin, TTL: time.Minute}
	h.Repositories["test"] = repo
	for range 2 {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1/repositories/test/large", nil))
		if w.Code != 200 || w.Body.String() != `{"name":"large","versions":{}}` {
			t.Fatalf("unexpected status %d", w.Code)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("metadata not cached")
	}
}

func TestOfflineRegistryRestart(t *testing.T) {
	var calls atomic.Int32
	sum := sha512.Sum512([]byte("archive"))
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Cache-Control", "public, max-age=0")
		switch r.URL.Path {
		case "/pkg":
			fmt.Fprintf(w, `{"name":"pkg","versions":{"1":{"dist":{"integrity":"sha512-%s","tarball":"/file.tgz"}}}}`, base64.StdEncoding.EncodeToString(sum[:]))
		case "/file.tgz":
			io.WriteString(w, "archive")
		default:
			http.Error(w, "unavailable", 500)
		}
	}))
	defer origin.Close()
	dir := t.TempDir()
	const meta = "http://localhost/repositories/test/pkg"
	var link string
	for _, stage := range []string{"warm", "forced", "disconnected"} {
		t.Run(stage, func(t *testing.T) {
			before := calls.Load()
			if stage == "disconnected" {
				origin.Close()
			}
			h, stop := proxy(t, dir, origin.URL, time.Minute)
			defer stop()
			repo := h.Repositories["test"]
			repo.Protocol = registry.Adapter{Format: npm.Format{}, Origin: repo.Origin, TTL: time.Minute}
			repo.OfflineGrace = 30 * 24 * time.Hour
			repo.OfflineOnly = stage == "forced"
			h.Repositories["test"] = repo
			get := func(path string, code int) string {
				t.Helper()
				w := httptest.NewRecorder()
				h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
				if w.Code != code {
					t.Fatalf("%s: %d %s", path, w.Code, w.Body)
				}
				if code == 200 && stage != "warm" && (w.Header().Get("Cache-Status") != "Bandar; fwd=stale" || w.Header().Get("Cache-Control") != "no-store") {
					t.Fatal(w.Header())
				}
				return w.Body.String()
			}
			raw := get(meta, 200)
			if stage != "warm" {
				r := httptest.NewRequest("GET", meta, nil)
				r.Header.Set("Accept", "application/vnd.npm.install-v1+json")
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				if w.Code != 200 || w.Body.String() != raw || w.Header().Get("Cache-Status") == "" {
					t.Fatal("missing full fallback for offline install", w.Code)
				}
			}
			_, tail, _ := strings.Cut(raw, `"tarball":"`)
			current, _, _ := strings.Cut(tail, `"`)
			if current == "" || link != "" && current != link {
				t.Fatal(raw)
			}
			link = current
			if get(link, 200) != "archive" {
				t.Fatal("archive changed")
			}
			if stage == "forced" {
				get(meta+"missing", 502)
				get("http://localhost/repositories/test/-/v1/search?text=pkg", 502)
				if h.Engine.Stats.Upstream.Load() != 0 || calls.Load() != before {
					t.Fatal("network used in offline mode")
				}
			}
		})
	}
}

func TestStandardNPMTarball(t *testing.T) {
	for _, pkg := range []string{"micromark-util-classify-character", "@scope/pkg"} {
		t.Run(pkg, func(t *testing.T) {
			name := pkg[strings.LastIndex(pkg, "/")+1:]
			path := pkg + "/-/" + name + "-1.1.0.tgz"
			sum := sha512.Sum512([]byte("archive"))
			var downloads atomic.Int32
			origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/" + pkg:
					fmt.Fprintf(w, `{"name":%q,"versions":{"1.1.0":{"dist":{"integrity":"sha512-%s","tarball":"http://%s/%s"}}}}`, pkg, base64.StdEncoding.EncodeToString(sum[:]), r.Host, path)
				case "/" + path:
					if downloads.Add(1) == 1 {
						io.WriteString(w, "corrupt")
						return
					}
					io.WriteString(w, "archive")
				default:
					t.Errorf("unexpected upstream path %s", r.URL.Path)
					http.NotFound(w, r)
				}
			}))
			defer origin.Close()
			h, stop := proxy(t, t.TempDir(), origin.URL, time.Minute)
			defer stop()
			repo := h.Repositories["test"]
			repo.Protocol = registry.Adapter{Format: npm.Format{}, Origin: repo.Origin, TTL: time.Minute}
			repo.Host = "mirror.example"
			h.Repositories["test"] = repo
			get := func(url string, code int) string {
				t.Helper()
				w := httptest.NewRecorder()
				h.ServeHTTP(w, httptest.NewRequest("GET", url, nil))
				if w.Code != code {
					t.Fatalf("%s: got %d, want %d", url, w.Code, code)
				}
				return w.Body.String()
			}
			base := "https://mirror.example/"
			get(base+path, 502)
			if get(base+path, 200) != "archive" {
				t.Fatal("incorrect bytes")
			}
			get(base+strings.Replace(path, "1.1.0", "9.9.9", 1), 404)
			raw := get(base+pkg, 200)
			_, tail, _ := strings.Cut(raw, `"tarball":"`)
			canonical, _, _ := strings.Cut(tail, `"`)
			if get(canonical, 200) != "archive" || downloads.Load() != 2 {
				t.Fatal("cache not shared")
			}
			repo.OfflineOnly = true
			h.Repositories["test"] = repo
			encoded := strings.Replace(path, "@scope/", "@scope%2f", 1)
			if get("http://localhost/repositories/test/"+encoded, 200) != "archive" {
				t.Fatal("offline archive unavailable")
			}
		})
	}
}

func TestNPMMetadataBandwidth(t *testing.T) {
	const install = "application/vnd.npm.install-v1+json"
	var calls atomic.Int32
	var wire atomic.Int64
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Accept-Encoding") != "gzip" {
			t.Error("missing gzip")
		}
		variant := "full"
		if strings.HasPrefix(r.Header.Get("Accept"), install) {
			variant = "install"
		}
		tag := fmt.Sprintf("%q", variant)
		if v := r.Header.Get("If-None-Match"); v != "" {
			if v != tag {
				t.Errorf("variant validator %s, expected %s", v, tag)
			}
			w.WriteHeader(304)
			return
		}
		w.Header().Set("ETag", tag)
		w.Header().Set("Cache-Control", "public, max-age=60")
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Vary", "Accept, Accept-Encoding")
		var buf bytes.Buffer
		z := gzip.NewWriter(&buf)
		fmt.Fprintf(z, `{"name":"pkg","versions":{},"kind":%q}`, variant)
		io.WriteString(z, strings.Repeat(" ", 1<<20))
		z.Close()
		wire.Add(int64(buf.Len()))
		w.Write(buf.Bytes())
	}))
	defer origin.Close()
	h, stop := proxy(t, t.TempDir(), origin.URL, time.Minute)
	defer stop()
	repo := h.Repositories["test"]
	repo.Protocol = registry.Adapter{Format: npm.Format{}, Origin: repo.Origin, TTL: time.Minute}
	repo.Client.Transport = registry.PublicTransport{RoundTripper: repo.Client.Transport}
	repo.Metrics = new(cache.RepositoryMetrics)
	h.Repositories["test"] = repo
	get := func(accept, kind string) {
		t.Helper()
		r := httptest.NewRequest("GET", "http://localhost/repositories/test/pkg", nil)
		r.Header.Set("Accept", accept)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"kind":"`+kind+`"`) || w.Header().Get("Content-Encoding") != "" {
			t.Fatal(w.Code, w.Body)
		}
	}
	get(install+", application/json;q=0.8", "install")
	get("application/json", "full")
	if err := h.Engine.Refresh(t.Context(), repo, "pkg"); err != nil {
		t.Fatal(err)
	}
	get("application/json", "full")
	get(install, "install")
	m := repo.Metrics
	if calls.Load() != 3 || m.RevalidatedBytes.Load() == 0 || m.UpstreamBytes.Load() != uint64(wire.Load()) || m.CompressionSaved.Load()+m.UpstreamBytes.Load() != m.Downloaded.Load() || m.Saved.Load() == 0 {
		t.Fatal(calls.Load(), wire.Load(), m.UpstreamBytes.Load(), m.CompressionSaved.Load(), m.Downloaded.Load())
	}
	t.Logf("decoded=%d received=%d gzip_saved=%d 304_estimate=%d", m.Downloaded.Load(), wire.Load(), m.CompressionSaved.Load(), m.RevalidatedBytes.Load())
}

func TestNPMGzipLimits(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Encoding", "gzip")
		var buf bytes.Buffer
		z := gzip.NewWriter(&buf)
		fmt.Fprintf(z, `{"name":%q,"versions":{}}`, r.URL.Path[1:])
		if r.URL.Path == "/large" {
			io.WriteString(z, strings.Repeat(" ", 4096))
		}
		z.Close()
		data := buf.Bytes()
		if r.URL.Path == "/broken" {
			data = data[:len(data)-1]
		}
		w.Write(data)
	}))
	defer origin.Close()
	h, stop := proxy(t, t.TempDir(), origin.URL, time.Minute)
	defer stop()
	repo := h.Repositories["test"]
	repo.Protocol = registry.Adapter{Format: npm.Format{}, Origin: repo.Origin, TTL: time.Minute, MaxMetadataBytes: 512}
	h.Repositories["test"] = repo
	for _, path := range []string{"large", "broken"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost/repositories/test/"+path, nil))
		if w.Code != 502 || h.Usage() != 0 {
			t.Fatal(path, w.Code, h.Usage())
		}
	}
}

func TestArchiveMissesShareConditionalMetadata(t *testing.T) {
	var docs, archives atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pkg" {
			archives.Add(1)
			if r.Header.Get("Accept-Encoding") != "identity" {
				t.Error("compressed archive request")
			}
			io.WriteString(w, "archive")
			return
		}
		if docs.Add(1) > 1 {
			if r.Header.Get("If-None-Match") != `"packument"` || !strings.HasPrefix(r.Header.Get("Accept"), "application/vnd.npm.install-v1+json") {
				t.Error("missing or wrong conditional request")
			}
			w.WriteHeader(304)
			return
		}
		w.Header().Set("ETag", `"packument"`)
		w.Header().Set("Cache-Control", "max-age=60")
		w.Header().Set("Age", "60")
		io.WriteString(w, `{"name":"pkg","versions":{"1":{"dist":{"tarball":"/one.tgz"}},"2":{"dist":{"tarball":"/two.tgz"}}}}`)
	}))
	defer origin.Close()
	h, stop := proxy(t, t.TempDir(), origin.URL, time.Minute)
	defer stop()
	repo := h.Repositories["test"]
	repo.Protocol = registry.Adapter{Format: npm.Format{}, Origin: repo.Origin, TTL: time.Minute}
	repo.Slots = make(chan struct{}, 1)
	h.Repositories["test"] = repo
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "http://localhost/repositories/test/pkg", nil)
	req.Header.Set("Accept", "application/vnd.npm.install-v1+json")
	h.ServeHTTP(w, req)
	var doc struct {
		Versions map[string]struct{ Dist struct{ Tarball string } }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &doc); err != nil || len(doc.Versions) != 2 {
		t.Fatal(w.Code, err)
	}
	var wg sync.WaitGroup
	for _, v := range doc.Versions {
		for range 4 {
			wg.Go(func() {
				w := httptest.NewRecorder()
				h.ServeHTTP(w, httptest.NewRequest("GET", v.Dist.Tarball, nil))
				if w.Code != 200 || w.Body.String() != "archive" {
					t.Error(w.Code, w.Body)
				}
			})
		}
	}
	wg.Wait()
	if docs.Load() != 2 || archives.Load() != 2 {
		t.Fatal(docs.Load(), archives.Load())
	}
}
