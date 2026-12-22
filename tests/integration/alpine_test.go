package integration

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/a1383n/bandar/internal/gateway"
	"github.com/a1383n/bandar/internal/protocols/alpine"
)

func apkProxy(t testing.TB, dir, origin string) (*gateway.Handler, func()) {
	h, stop := proxy(t, dir, origin, time.Minute)
	r := h.Repositories["test"]
	r.Protocol = alpine.Adapter{MetadataTTL: time.Minute}
	r.Client.Transport = alpine.Transport{RoundTripper: r.Client.Transport}
	h.Repositories["test"] = r
	return h, stop
}

func TestAlpineStreaming(t *testing.T) {
	large := bytes.Repeat([]byte{0x1f, 0x8b, 0x08}, 1<<20)
	var index, archive, missing, partial atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" {
			t.Error("forwarded client origin")
		}
		w.Header().Set("Vary", "Accept-Encoding, Origin")
		switch r.URL.Path {
		case "/root/edge/testing/aarch64/Packages.adb":
			w.Header().Set("ETag", `"v1"`)
			switch index.Add(1) {
			case 1:
				w.Header().Set("Cache-Control", "max-age=0")
				w.Write(large)
			case 2:
				if r.Header.Get("If-None-Match") != `"v1"` {
					t.Error("missing validator")
				}
				w.Header().Set("Cache-Control", "max-age=60")
				w.WriteHeader(304)
			default:
				t.Error("unexpected index download")
			}
		case "/root/edge/testing/aarch64/test-1-r0.apk":
			archive.Add(1)
			w.Header().Set("Age", "472429")
			w.Write(large)
		case "/root/edge/testing/aarch64/missing.apk":
			missing.Add(1)
			w.WriteHeader(404)
		case "/root/edge/testing/aarch64/bad.apk":
			if partial.Add(1) == 1 {
				w.Header().Set("Content-Length", "10")
			}
			io.WriteString(w, "ok")
		case "/root/edge/testing/aarch64/limited.apk":
			w.Header().Set("Retry-After", "30")
			w.WriteHeader(429)
		case "/root/edge/testing/aarch64/unsafe.apk":
			w.Header().Add("Vary", "Authorization")
			w.Write(large)
		case "/root/edge/testing/aarch64/encoded.apk":
			w.Header().Set("Content-Encoding", "gzip")
			w.Write(large)
		default:
			t.Error(r.URL.Path)
			w.WriteHeader(500)
		}
	}))
	defer origin.Close()
	dir := t.TempDir()
	h, stop := apkProxy(t, dir, origin.URL+"/root/")
	const prefix = "edge/testing/aarch64/"
	fetch := func(name string) *httptest.ResponseRecorder {
		return request(h, "GET", prefix+name, map[string]string{"Origin": "https://example.test"})
	}
	for range 3 {
		if r := fetch("Packages.adb"); r.Code != 200 || !bytes.Equal(r.Body.Bytes(), large) {
			t.Errorf("large index %d", r.Code)
		}
	}
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if r := fetch("test-1-r0.apk"); r.Code != 200 || !bytes.Equal(r.Body.Bytes(), large) {
				t.Errorf("package %d", r.Code)
			}
		})
	}
	wg.Wait()
	for _, tc := range []struct {
		name   string
		status int
	}{{"missing.apk", 404}, {"missing.apk", 404}, {"bad.apk", 502}, {"bad.apk", 200}, {"limited.apk", 429}, {"unsafe.apk", 502}, {"other.zip", 404}} {
		if r := fetch(tc.name); r.Code != tc.status {
			t.Errorf("%s status %d", tc.name, r.Code)
		}
	}
	stop()
	h, stop = apkProxy(t, dir, origin.URL+"/root/")
	defer stop()
	if r := fetch("encoded.apk"); r.Code != 502 {
		t.Errorf("cached encoded package: %d", r.Code)
	}
	r := request(h, "HEAD", prefix+"test-1-r0.apk", nil)
	if r.Code != 200 || r.Body.Len() != 0 || r.Header().Get("Content-Length") != fmt.Sprint(len(large)) {
		t.Error("HEAD", r.Code)
	}
	if index.Load() != 2 || archive.Load() != 1 || missing.Load() != 1 || partial.Load() != 2 {
		t.Fatal(index.Load(), archive.Load(), missing.Load(), partial.Load())
	}
}

func TestAlpineExpiry(t *testing.T) {
	var calls atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Age", "400")
		if strings.HasSuffix(r.URL.Path, ".apk") {
			w.Header().Set("Cache-Control", "max-age=300")
		}
		if calls.Add(1)%2 == 0 {
			w.WriteHeader(500)
			return
		}
		io.WriteString(w, "first")
	}))
	defer origin.Close()
	h, stop := apkProxy(t, t.TempDir(), origin.URL)
	defer stop()
	for _, name := range []string{"x86_64/APKINDEX.tar.gz", "x86_64/pkg-1-r0.apk"} {
		if r := request(h, "GET", name, nil); r.Code != 200 {
			t.Fatal(r.Code)
		}
		if r := request(h, "GET", name, nil); r.Code != 502 {
			t.Fatal("served expired object", r.Code)
		}
	}
}

type discardResponse struct{ header http.Header }

func (d discardResponse) Header() http.Header         { return d.header }
func (d discardResponse) Write(p []byte) (int, error) { return len(p), nil }
func (d discardResponse) WriteHeader(status int) {
	if status != 200 {
		panic(status)
	}
}

func BenchmarkAlpineCache(b *testing.B) {
	for _, size := range []int{64 << 10, 4 << 20} {
		for _, warm := range []bool{false, true} {
			b.Run(fmt.Sprintf("bytes=%d/warm=%t", size, warm), func(b *testing.B) {
				payload := make([]byte, size)
				origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if !warm {
						w.Header().Set("Cache-Control", "max-age=0")
					}
					w.Write(payload)
				}))
				defer origin.Close()
				h, stop := apkProxy(b, b.TempDir(), origin.URL)
				defer stop()
				fetch := func(i int) {
					path := fmt.Sprintf("/repositories/test/x86_64/pkg-%d-r0.apk", i)
					h.ServeHTTP(discardResponse{make(http.Header)}, httptest.NewRequest("GET", path, nil))
				}
				if warm {
					fetch(0)
				}
				b.ReportAllocs()
				b.SetBytes(int64(size))
				for b.Loop() {
					fetch(0)
				}
			})
		}
	}
}
