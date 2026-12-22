package e2e

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLiveAPT(t *testing.T) {
	if os.Getenv("BANDAR_APT_LIVE") != "1" {
		t.Skip("set BANDAR_APT_LIVE=1 to test real archives")
	}
	var wait time.Duration
	if value := os.Getenv("BANDAR_APT_ROLLOVER_WAIT"); value != "" {
		var err error
		wait, err = time.ParseDuration(value)
		if err != nil || wait < time.Minute {
			t.Fatal("BANDAR_APT_ROLLOVER_WAIT must be at least 1m")
		}
	}
	for _, archive := range []struct{ name, origin, suite string }{
		{"ubuntu", "https://archive.ubuntu.com/ubuntu", "noble"},
		{"debian", "https://deb.debian.org/debian", "trixie"},
	} {
		t.Run(archive.name, func(t *testing.T) {
			t.Parallel()
			prefix := "BANDAR_" + strings.ToUpper(archive.name)
			origin := os.Getenv(prefix + "_ORIGIN")
			if origin == "" {
				origin = archive.origin
			}
			if !strings.HasPrefix(origin, "https://") {
				t.Fatal("live archive origin must use HTTPS")
			}
			ring := os.Getenv(prefix + "_KEYRING")
			if ring == "" {
				ring = "/usr/share/keyrings/" + archive.name + "-archive-keyring.gpg"
			}
			ring, err := filepath.Abs(ring)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = os.Stat(ring); err != nil {
				t.Fatalf("distribution keyring: %v", err)
			}
			dir := t.TempDir()
			addr := startBandar(t, dir, fmt.Sprintf("  - name: live\n    type: apt\n    upstream: %q\n    metadata_ttl: 1s\n", origin))
			base := "http://" + addr + "/repositories/live"
			updates := archive.suite + "-updates"
			apt := aptClient(t, dir, fmt.Sprintf("deb [arch=amd64 signed-by=%s] %s %s main\ndeb [arch=amd64 signed-by=%s] %s %s main\n", ring, base, archive.suite, ring, base, updates))
			apt("update")
			original := releaseDigest(t, dir, updates)
			t.Logf("cold update verified %s InRelease sha256=%x", updates, original)
			apt("download", "hello")
			path := onlyFile(t, filepath.Join(dir, "hello_*.deb"))
			contents, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.Remove(path); err != nil {
				t.Fatal(err)
			}
			before := liveCounters(t, addr)
			apt("download", "hello")
			recreated, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			after := liveCounters(t, addr)
			if sha256.Sum256(recreated) != sha256.Sum256(contents) || after.hits <= before.hits || after.upstream != before.upstream {
				t.Fatalf("second download did not hit cache exclusively: before=%+v after=%+v", before, after)
			}
			t.Logf("warm download verified sha256=%x without upstream requests", sha256.Sum256(contents))
			deadline := time.Now().Add(wait)
			time.Sleep(1100 * time.Millisecond)
			before = liveCounters(t, addr)
			for {
				apt("update")
				changed := releaseDigest(t, dir, updates)
				after = liveCounters(t, addr)
				if after.upstream <= before.upstream {
					t.Fatal("update did not contact upstream")
				}
				if changed != original {
					t.Logf("authenticated rollover for %s: %x -> %x", updates, original, changed)
					if err = os.Remove(path); err != nil {
						t.Fatal(err)
					}
					apt("download", "hello")
					return
				}
				if wait == 0 {
					t.Log("authenticated metadata revalidated; no rollover observed")
					return
				}
				if time.Now().Add(time.Minute).After(deadline) {
					t.Fatal("no upstream metadata rollover observed inside configured window")
				}
				before = after
				time.Sleep(time.Minute)
			}
		})
	}
}

func onlyFile(t *testing.T, pattern string) string {
	t.Helper()
	matches, err := filepath.Glob(pattern)
	if err != nil || len(matches) != 1 {
		t.Fatalf("expected one file matching %q, found %v (%v)", pattern, matches, err)
	}
	return matches[0]
}

func releaseDigest(t *testing.T, dir, suite string) [32]byte {
	t.Helper()
	path := onlyFile(t, filepath.Join(dir, "apt", "lists", "*_dists_"+suite+"_InRelease"))
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return sha256.Sum256(data)
}

type counters struct{ hits, upstream uint64 }

func liveCounters(t *testing.T, addr string) counters {
	t.Helper()
	client := http.Client{Timeout: 5 * time.Second}
	response, err := client.Get("http://" + addr + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if err != nil || response.StatusCode != 200 {
		t.Fatalf("metrics: HTTP %d: %v", response.StatusCode, err)
	}
	result := counters{}
	fields := map[string]*uint64{"bandar_cache_hits_total": &result.hits, "bandar_upstream_requests_total": &result.upstream}
	for line := range strings.SplitSeq(string(data), "\n") {
		name, value, _ := strings.Cut(line, " ")
		if field := fields[name]; field != nil {
			*field, err = strconv.ParseUint(value, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			delete(fields, name)
		}
	}
	if len(fields) != 0 {
		t.Fatal("missing cache metrics")
	}
	return result
}
