package integration

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/a1383n/bandar/internal/protocols/oci"
)

func TestDockerProxy(t *testing.T) {
	const root = "/v2/team/app/"
	const body = `{"schemaVersion":2,"manifests":[]}`
	const layer = "layer bytes"
	sum := func(s string) string { return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(s))) }
	blob := root + "blobs/" + sum(layer)
	var calls atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "" {
			t.Error("client credentials forwarded")
		}
		if strings.Contains(r.URL.Path, "/manifests/") {
			if !strings.Contains(r.Header.Get("Accept"), "application/vnd.oci.image.index.v1+json") {
				t.Error("missing index type")
			}
			w.Header().Set("Vary", "Accept, Accept-Encoding")
			w.Header().Set("Content-Type", "application/vnd.oci.image.index.v1+json")
			w.Header().Set("Docker-Content-Digest", sum(body))
			if strings.HasSuffix(r.URL.Path, "bad") {
				fmt.Fprint(w, body+" ")
				return
			}
			fmt.Fprint(w, body)
			return
		}
		fmt.Fprint(w, layer)
	}))
	defer origin.Close()
	h, closeProxy := proxy(t, t.TempDir(), origin.URL, time.Minute)
	defer closeProxy()
	repo := h.Repositories["test"]
	repo.Protocol = oci.Adapter{MetadataTTL: time.Minute}
	repo.Client = oci.Client(repo.Client)
	h.Repositories["test"] = repo
	send := func(method, path string, status int) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("Authorization", "Bearer client")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body)
		}
		return w
	}
	send("GET", "/v2/", 200)
	send("POST", root+"blobs/uploads/", 405)
	send("PUT", root+"manifests/latest", 405)
	send("GET", "/repositories/test"+blob, 404)
	send("GET", root+"blobs/latest", 404)
	send("GET", root+"../manifests/latest", 404)
	if calls.Load() != 0 {
		t.Fatal("unexpected origin call")
	}
	for range 2 {
		w := send("GET", root+"manifests/latest", 200)
		if w.Body.String() != body || w.Header().Get("Docker-Content-Digest") != sum(body) {
			t.Fatal("manifest changed")
		}
		send("HEAD", blob, 200)
		if send("GET", blob, 200).Body.String() != layer {
			t.Fatal("layer changed")
		}
	}
	if calls.Load() != 2 {
		t.Fatal(calls.Load())
	}
	send("GET", root+"manifests/"+sum(body), 200)
	for range 2 {
		send("GET", root+"blobs/"+sum("other"), 502)
		send("GET", root+"manifests/bad", 502)
	}
	if calls.Load() != 7 {
		t.Fatal("cached corrupt representation")
	}
}

func TestConflictingRegistryRevalidation(t *testing.T) {
	const doc = `{"schemaVersion":2,"manifests":[]}`
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"stable"`)
		if r.Header.Get("If-None-Match") != "" {
			w.Header().Set("Docker-Content-Digest", "sha256:"+strings.Repeat("a", 64))
			w.Header().Set("Cache-Control", "max-age=600")
			w.WriteHeader(304)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Type", "application/vnd.oci.image.index.v1+json")
		fmt.Fprint(w, doc)
	}))
	defer origin.Close()
	h, done := proxy(t, t.TempDir(), origin.URL, time.Hour)
	defer done()
	repo := h.Repositories["test"]
	repo.Protocol = oci.Adapter{MetadataTTL: time.Hour}
	h.Repositories["test"] = repo
	for _, want := range []int{200, 502, 502} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/v2/library/test/manifests/tag", nil))
		if w.Code != want {
			t.Fatalf("got %d want %d", w.Code, want)
		}
	}
}
