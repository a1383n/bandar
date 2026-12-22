package e2e

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestAPTMetadataRollover(t *testing.T) {
	if os.Getenv("BANDAR_APT_E2E") != "1" {
		t.Skip("set BANDAR_APT_E2E=1 to run the local APT client test")
	}
	fixture, err := filepath.Abs("../fixtures/apt")
	if err != nil {
		t.Fatal(err)
	}
	var generations [2][]byte
	for i, name := range []string{"first.InRelease", "second.InRelease"} {
		generations[i], err = os.ReadFile(filepath.Join(fixture, "rollover", name))
		if err != nil {
			t.Fatal(err)
		}
	}
	var generation atomic.Int32
	indexPrefix := "/dists/stable/main/binary-amd64"
	secondIndex := http.StripPrefix(indexPrefix, http.FileServer(http.Dir(filepath.Join(fixture, "rollover"))))
	var indexRequests atomic.Int64
	files := http.FileServer(http.Dir(filepath.Join(fixture, "repo")))
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		active := generation.Load()
		if active == 1 && (r.URL.Path == indexPrefix+"/Packages" || r.URL.Path == indexPrefix+"/Packages.gz") {
			indexRequests.Add(1)
			secondIndex.ServeHTTP(w, r)
			return
		}
		if r.URL.Path != "/dists/stable/InRelease" {
			files.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("ETag", fmt.Sprintf("\"generation-%d\"", active))
		http.ServeContent(w, r, "InRelease", time.Unix(1577923200+86400*int64(active), 0), bytes.NewReader(generations[active]))
	}))
	defer origin.Close()
	dir := t.TempDir()
	keyring := filepath.Join(fixture, "rollover", "archive.gpg")
	addr := startBandar(t, dir, fmt.Sprintf("  - name: test\n    type: apt\n    upstream: %q\n    allow_private: true\n    metadata_ttl: 1s\n    keyring: %q\n", origin.URL, keyring))
	apt := aptClient(t, dir, fmt.Sprintf("deb [arch=amd64 signed-by=%s] http://%s/repositories/test stable main\n", keyring, addr))
	for i, expected := range generations {
		if i > 0 {
			time.Sleep(1100 * time.Millisecond)
		}
		generation.Store(int32(i))
		apt("update")
		if actual := releaseDigest(t, dir, "stable"); actual != sha256.Sum256(expected) {
			t.Fatalf("APT has incorrect signed bytes for generation %d: %x", i, actual)
		}
	}
	if indexRequests.Load() == 0 {
		t.Fatal("APT did not fetch the revised index")
	}
	apt("download", "bandar-fixture")
}
