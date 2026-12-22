package e2e

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCrashDuringFill(t *testing.T) {
	if os.Getenv("BANDAR_APT_E2E") != "1" {
		t.Skip("run make e2e")
	}
	var calls atomic.Int32
	payload := strings.Repeat("z", 256<<10)
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		if calls.Add(1) == 1 {
			io.WriteString(w, payload[:128<<10])
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		io.WriteString(w, payload)
	}))
	t.Cleanup(origin.Close)
	dir := t.TempDir()
	cfg := fmt.Sprintf("  - name: test\n    type: apt\n    upstream: %q\n    allow_private: true\n", origin.URL)
	addr, cmd := launchBandar(t, dir, cfg)
	client := &http.Client{Timeout: 15 * time.Second}
	defer client.CloseIdleConnections()
	get := func(host string) bool {
		res, err := client.Get("http://" + host + "/repositories/test/pool/example.deb")
		if err != nil {
			return false
		}
		defer res.Body.Close()
		b, err := io.ReadAll(res.Body)
		return err == nil && res.StatusCode == 200 && string(b) == payload
	}
	finished := make(chan bool, 1)
	go func() { finished <- get(addr) }()
	tmp := filepath.Join(dir, "data", "tmp")
	for deadline := time.Now().Add(5 * time.Second); ; {
		files, err := os.ReadDir(tmp)
		if err != nil {
			t.Fatal(err)
		}
		if len(files) == 1 {
			if info, err := files[0].Info(); err == nil && info.Size() > 0 {
				break
			}
		}
		if time.Now().After(deadline) {
			cmd.Process.Kill()
			t.Fatal("no staging file")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if cmd.Wait() == nil || <-finished {
		t.Fatal("interrupted response was successful")
	}
	addr = startBandar(t, dir, cfg)
	if files, err := os.ReadDir(tmp); err != nil || len(files) != 0 {
		t.Fatal("staging not recovered")
	}
	if !get(addr) || !get(addr) || calls.Load() != 2 {
		t.Fatal("bad retry or cache hit", calls.Load())
	}
}
