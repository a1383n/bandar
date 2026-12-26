package gateway

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/a1383n/bandar/internal/telemetry"
	"golang.org/x/sys/unix"
)

var started = time.Now()

type Monitor struct {
	Version, Data       string
	Capacity            int64
	Inventory           func(context.Context) (telemetry.Snapshot, error)
	snapshot            atomic.Pointer[telemetry.Snapshot]
	refreshed           atomic.Int64
	Active, Connections atomic.Int64
	GCBytes             atomic.Uint64
	GC, HTTP            telemetry.Histogram
	responses           sync.Map
}

func (m *Monitor) ConnState(_ net.Conn, state http.ConnState) {
	switch state {
	case http.StateNew:
		m.Connections.Add(1)
	case http.StateClosed, http.StateHijacked:
		m.Connections.Add(-1)
	}
}

func (m *Monitor) Watch(ctx context.Context) {
	for {
		query, cancel := context.WithTimeout(ctx, 2*time.Second)
		snap, err := m.Inventory(query)
		cancel()
		if err == nil {
			m.snapshot.Store(&snap)
			m.refreshed.Store(time.Now().Unix())
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
	}
}

func (m *Monitor) record(method string, status int, d time.Duration) {
	if method != "GET" && method != "HEAD" && method != "POST" {
		method = "OTHER"
	}
	key := fmt.Sprintf(`method="%s",status="%d"`, method, status)
	v, _ := m.responses.LoadOrStore(key, new(atomic.Uint64))
	v.(*atomic.Uint64).Add(1)
	m.HTTP.Observe(d)
}

type exposition struct {
	http.ResponseWriter
	seen map[string]bool
}

func (e exposition) header(name, kind, help string) {
	if e.seen[name] {
		return
	}
	e.seen[name] = true
	fmt.Fprintf(e, "# HELP %s %s\n# TYPE %s %s\n", name, help, name, kind)
}

func (e exposition) put(key, help string, value any, labels ...string) {
	name := "bandar_" + key
	kind := "gauge"
	if strings.HasSuffix(key, "_total") {
		kind = "counter"
	}
	e.header(name, kind, help)
	if len(labels) > 0 {
		name += "{" + labels[0] + "}"
	}
	fmt.Fprintln(e, name, value)
}

func (e exposition) hist(key, help string, h *telemetry.Histogram, label string) {
	name := "bandar_" + key
	e.header(name, "histogram", help)
	prefix, suffix := "", ""
	if label != "" {
		prefix = label + ","
		suffix = "{" + label + "}"
	}
	var count uint64
	for i := range h.Buckets {
		count += h.Buckets[i].Load()
		le := "+Inf"
		if i < len(telemetry.Bounds) {
			le = strconv.FormatFloat(telemetry.Bounds[i], 'g', -1, 64)
		}
		fmt.Fprintf(e, "%s_bucket{%sle=%q} %d\n", name, prefix, le, count)
	}
	fmt.Fprintf(e, "%s_sum%s %g\n%s_count%s %d\n", name, suffix, float64(h.Nanos.Load())/1e9, name, suffix, count)
}

func (h *Handler) metrics(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	e := exposition{w, map[string]bool{}}
	m, s := &h.Monitor, &h.Engine.Stats
	e.put("http_requests_total", "Completed HTTP requests including probes.", h.Requests.Load())
	e.put("http_duration_seconds_total", "Cumulative request duration in seconds.", float64(h.DurationNanos.Load())/1e9)
	e.put("http_active_requests", "In-flight requests including this scrape.", m.Active.Load())
	e.put("http_connections", "Open client connections including idle.", m.Connections.Load())
	e.hist("http_request_duration_seconds", "End-to-end HTTP handler duration.", &m.HTTP, "")
	m.responses.Range(func(k, v any) bool {
		e.put("http_responses_total", "Completed HTTP responses.", v.(*atomic.Uint64).Load(), k.(string))
		return true
	})
	e.put("served_bytes_total", "Repository payload bytes written.", h.Served.Load())
	e.put("cache_hits_total", "Fresh cache lookups including cached 404s.", s.Hits.Load())
	e.put("cache_misses_total", "Misses including refreshes and joined requests.", s.Misses.Load())
	e.put("coalesced_total", "Requests joining an existing fill.", s.Coalesced.Load())
	e.put("upstream_requests_total", "Engine upstream attempts.", s.Upstream.Load())
	e.put("fetch_failures_total", "Failed shared fills.", s.Failures.Load())
	e.put("revalidations_total", "Accepted upstream 304 responses.", s.Revalidations.Load())
	e.put("downloaded_bytes_total", "Bytes successfully staged and published.", s.Downloaded.Load())
	e.put("active_downloads", "Occupied transfer slots.", h.Engine.ActiveDownloads())
	e.put("integrity_failures_total", "Detected integrity failures.", s.IntegrityFailures.Load())
	e.put("storage_bytes", "Blob and reservation bytes.", h.Usage())
	e.put("storage_capacity_bytes", "Configured storage ceiling.", m.Capacity)
	var fs unix.Statfs_t
	if unix.Statfs(m.Data, &fs) == nil {
		e.put("disk_available_bytes", "Filesystem bytes available to this user.", fs.Bavail*uint64(fs.Bsize))
	}
	e.put("gc_runs_total", "Successful storage sweeps.", s.GarbageCollections.Load())
	e.put("gc_blobs_removed_total", "Orphan files reclaimed.", s.CollectedBlobs.Load())
	e.put("gc_reclaimed_bytes_total", "Net storage bytes reclaimed by successful sweeps.", m.GCBytes.Load())
	e.hist("gc_duration_seconds", "Duration of attempted sweeps.", &m.GC, "")
	e.put("uptime_seconds", "Time since process initialization.", time.Since(started).Seconds())
	e.put("build_info", "Build and runtime identity.", 1, fmt.Sprintf(`version=%q,go_version=%q,os=%q,arch=%q`, m.Version, runtime.Version(), runtime.GOOS, runtime.GOARCH))
	e.put("goroutines", "Live Go goroutines.", runtime.NumGoroutine())
	var usage unix.Rusage
	if unix.Getrusage(unix.RUSAGE_SELF, &usage) == nil {
		e.put("process_cpu_seconds_total", "User and system CPU time.", float64(usage.Utime.Nano()+usage.Stime.Nano())/1e9)
	}
	if b, err := os.ReadFile("/proc/self/statm"); err == nil {
		if fields := strings.Fields(string(b)); len(fields) > 1 {
			if pages, err := strconv.ParseUint(fields[1], 10, 64); err == nil {
				e.put("process_resident_memory_bytes", "Resident set size.", pages*uint64(os.Getpagesize()))
			}
		}
	}
	snap := m.snapshot.Load()
	e.put("inventory_timestamp_seconds", "Last successful inventory snapshot or zero.", m.refreshed.Load())
	if snap != nil {
		e.put("storage_blobs", "Unique referenced blobs.", snap.Blobs)
		e.put("deduplicated_bytes", "Logical bytes minus unique referenced bytes.", snap.Saved)
	}
	for name, repo := range h.Repositories {
		r := repo.Metrics
		if r == nil {
			continue
		}
		label := fmt.Sprintf("repository=%q", name)
		if snap != nil {
			v := snap.Repos[repo.Identity]
			e.put("repository_artifacts", "Retained positive mappings.", v.Count, label)
			e.put("repository_logical_bytes", "Logical bytes across mappings.", v.Bytes, label)
		}
		e.hist("upstream_request_duration_seconds", "Time to response headers or error per engine attempt.", &r.Latency, label)
		if state := r.Up.Load(); state != 0 {
			e.put("upstream_up", "Last attempt reachable without auth, rate or server error.", max(state, 0), label)
		}
		e.put("upstream_last_success_timestamp_seconds", "Last 2xx or 3xx header timestamp or zero.", r.LastSuccess.Load(), label)
		e.put("repository_hits_total", "Fresh lookups.", r.Hits.Load(), label)
		e.put("repository_misses_total", "Missed lookups.", r.Misses.Load(), label)
		e.put("repository_stale_total", "Stale fallbacks.", r.Stale.Load(), label)
		e.put("repository_failures_total", "Resolution failures.", r.Failures.Load(), label)
		e.put("repository_negative_hits_total", "Cached 404 hits.", r.Negative.Load(), label)
		e.put("repository_bypass_total", "Bypass requests.", r.Bypass.Load(), label)
		e.put("repository_invalidations_total", "Successful invalidation commands.", r.Invalidations.Load(), label)
		e.put("repository_upstream_body_bytes_total", "Upstream response body bytes read before decompression.", r.UpstreamBytes.Load(), label)
		e.put("repository_compression_saved_bytes_total", "Decoded minus compressed bytes on successful fills.", r.CompressionSaved.Load(), label)
		e.put("repository_revalidated_bytes_total", "Estimated upstream body bytes avoided by 304 responses.", r.RevalidatedBytes.Load(), label)
		e.put("repository_downloaded_bytes_total", "Published bytes.", r.Downloaded.Load(), label)
		e.put("repository_served_bytes_total", "Payload bytes written.", r.Served.Load(), label)
		e.put("repository_cache_served_bytes_total", "Estimated avoided bytes on fresh or stale hits.", r.Saved.Load(), label)
		e.put("repository_retries_total", "Engine retries.", r.Retries.Load(), label)
		e.put("repository_rate_limits_total", "Upstream 429 responses.", r.Limited.Load(), label)
		e.put("repository_timeouts_total", "Upstream timeouts before headers.", r.Timeouts.Load(), label)
		e.put("repository_token_hits_total", "Bearer token cache hits.", r.TokenHits.Load(), label)
		e.put("repository_token_misses_total", "Bearer token cache misses.", r.TokenMisses.Load(), label)
	}
}
