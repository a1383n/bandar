package integration

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/a1383n/bandar/internal/protocols/alpine"
)

func TestRepositoryMounts(t *testing.T) {
	var calls atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%d %s", calls.Add(1), r.URL.Path)
	}))
	defer origin.Close()
	h, stop := proxy(t, t.TempDir(), origin.URL, time.Hour)
	defer stop()
	apt := h.Repositories["test"]
	apt.Host, apt.Path = "mirror.example", "/docker/"
	h.Repositories["test"] = apt
	apk := apt
	apk.Identity, apk.Path, apk.Protocol = "alpine", "/alpine/", alpine.Adapter{MetadataTTL: time.Minute}
	h.Repositories["alpine"] = apk
	other := apt
	other.Identity, other.Host = "other", "other.example"
	h.Repositories["other"] = other
	get := func(target string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "https://"+target, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	check := func(target, want string) {
		t.Helper()
		if w := get(target); w.Code != 200 || w.Body.String() != want {
			t.Errorf("%s: %d %q", target, w.Code, w.Body.String())
		}
	}
	check("MIRROR.example:443/docker/pool/a.deb", "1 /pool/a.deb")
	check("mirror.example/docker/pool/a.deb", "1 /pool/a.deb")
	check("other.example/docker/pool/a.deb", "2 /pool/a.deb")
	check("mirror.example/alpine/edge/main/x86_64/APKINDEX.tar.gz", "3 /edge/main/x86_64/APKINDEX.tar.gz")
	for _, target := range []string{"wrong.example/docker/pool/a.deb", "mirror.example/repositories/test/pool/a.deb", "mirror.example/docker2/pool/a.deb", "mirror.example/docker%2fpool/a.deb", "mirror.example/docker/pool/%2e%2e/a.deb", "mirror.example/docker/pool/a?query"} {
		if w := get(target); w.Code < 400 {
			t.Errorf("accepted %s", target)
		}
	}
	if calls.Load() != 3 {
		t.Fatal(calls.Load())
	}
	// Changing a public route preserves the same cached object.
	apt.Path = ""
	h.Repositories["test"] = apt
	check("mirror.example/repositories/test/pool/a.deb", "1 /pool/a.deb")
	if get("wrong.example/repositories/test/pool/a.deb").Code < 400 {
		t.Fatal("host restriction bypassed")
	}
	apt.Path = "/"
	h.Repositories["test"] = apt
	delete(h.Repositories, "alpine")
	check("mirror.example/pool/a.deb", "1 /pool/a.deb")
	check("mirror.example/healthz", "")
	if get("mirror.example/v2/").Code < 400 || calls.Load() != 3 {
		t.Fatal("root captured reserved path")
	}
}
