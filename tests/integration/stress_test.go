package integration

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Use a real loopback listener and an isolated on-disk cache. Never contact
// the configured deployment or a public mirror.
func TestProxyBurst(t *testing.T) {
	if os.Getenv("BANDAR_STRESS") != "1" {
		t.Skip("set BANDAR_STRESS=1 for loopback load tests")
	}
	payload := strings.Repeat("0123456789abcdef", 4096)
	var calls atomic.Int64
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		time.Sleep(75 * time.Millisecond)
		io.WriteString(w, payload)
	}))
	defer origin.Close()
	h, done := proxy(t, t.TempDir(), origin.URL, time.Hour)
	defer done()
	server := httptest.NewServer(h)
	defer server.Close()
	transport := &http.Transport{MaxIdleConnsPerHost: 1000, IdleConnTimeout: time.Minute}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 30 * time.Second}
	for _, n := range []int{100, 1000} {
		for _, phase := range []string{"cold", "warm", "distinct"} {
			t.Run(fmt.Sprintf("%d/%s", n, phase), func(t *testing.T) {
				before := calls.Load()
				var ok, busy atomic.Int64
				durations := make([]time.Duration, n)
				gate := make(chan struct{})
				var group sync.WaitGroup
				for i := range n {
					group.Go(func() {
						path := fmt.Sprintf("%s/repositories/test/pool/%d", server.URL, n)
						if phase == "distinct" {
							path += fmt.Sprintf("-%d", i)
						}
						<-gate
						start := time.Now()
						res, err := client.Get(path)
						if err != nil {
							t.Error(err)
							return
						}
						defer res.Body.Close()
						body, err := io.ReadAll(res.Body)
						durations[i] = time.Since(start)
						switch {
						case err != nil:
							t.Error(err)
						case res.StatusCode == 200 && string(body) == payload:
							ok.Add(1)
						case res.StatusCode == 503 && phase == "distinct" && res.Header.Get("Retry-After") == "1":
							busy.Add(1)
						default:
							t.Errorf("incorrect status or bytes: %d size=%d", res.StatusCode, len(body))
						}
					})
				}
				close(gate)
				group.Wait()
				upstream := calls.Load() - before
				slices.Sort(durations)
				t.Logf("ok=%d busy=%d upstream=%d p50=%v p95=%v", ok.Load(), busy.Load(), upstream, durations[n/2], durations[n*95/100])
				if ok.Load() == 0 || ok.Load()+busy.Load() != int64(n) || phase == "cold" && upstream != 1 || phase == "warm" && upstream != 0 || phase == "distinct" && upstream != ok.Load() {
					t.Fatal("unexpected fill count")
				}
			})
		}
	}
	if h.Usage() != int64(len(payload)) {
		t.Fatal("duplicate disk usage", h.Usage())
	}
}
