package gateway

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/a1383n/bandar/internal/cache"
	"github.com/a1383n/bandar/internal/core"
)

type Handler struct {
	AdminToken       string
	AccessLog        bool
	MaxArtifactBytes int64
	Engine           *cache.Engine
	Repositories     map[string]cache.Repository
	Usage            func() int64
	Requests         atomic.Uint64
	DurationNanos    atomic.Uint64
	Served           atomic.Uint64
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	defer func() {
		elapsed := time.Since(start)
		h.Requests.Add(1)
		h.DurationNanos.Add(uint64(elapsed))
	}()
	switch r.URL.Path {
	case "/healthz", "/readyz", "/metrics":
		h.serve(w, r, new(string))
		return
	}
	cacheResult := "none"
	if !h.AccessLog || !slog.Default().Enabled(r.Context(), slog.LevelInfo) {
		h.serve(w, r, &cacheResult)
		return
	}
	recorder := &statusWriter{ResponseWriter: w, status: http.StatusOK}
	h.serve(recorder, r, &cacheResult)
	slog.InfoContext(r.Context(), "HTTP access", "status", recorder.status,
		"duration_ms", float64(time.Since(start))/float64(time.Millisecond), "cache_result", cacheResult)
}

func (h *Handler) serve(w http.ResponseWriter, r *http.Request, cacheResult *string) {
	if strings.HasPrefix(r.URL.Path, "/admin/") {
		h.admin(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
		http.Error(w, "request body unsupported", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	switch r.URL.Path {
	case "/healthz", "/readyz":
		w.WriteHeader(http.StatusOK)
		return
	case "/metrics":
		h.metrics(w)
		return
	}
	registry := strings.HasPrefix(r.URL.Path, "/v2/")
	name, path, ok := parseRoute(r)
	if registry {
		host := r.Host
		if v, _, err := net.SplitHostPort(host); err == nil {
			host = v
		}
		for n, repo := range h.Repositories {
			if repo.Protocol.Name() == "docker" && (repo.Host == "" || strings.EqualFold(repo.Host, host)) {
				name, path, ok = n, strings.TrimPrefix(r.URL.Path, "/"), r.URL.RawQuery == "" && !r.URL.ForceQuery && r.URL.RawPath == "" && len(r.URL.Path) <= 4096
				break
			}
		}
		if ok {
			w.Header().Set("Docker-Distribution-API-Version", "registry/2.0")
			if path == "v2/" {
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, "{}")
				return
			}
		}
	}
	if !ok {
		http.Error(w, "invalid repository path", http.StatusBadRequest)
		return
	}
	repo, ok := h.Repositories[name]
	if !ok || registry != (repo.Protocol.Name() == "docker") {
		http.NotFound(w, r)
		return
	}
	release, ok := h.Engine.ReadLease()
	if !ok {
		busy(w)
		return
	}
	defer release()
	if repo.Protocol.Policy(core.CacheKey{Path: path}).Mode == core.CacheBypass {
		*cacheResult = "bypass"
		err := h.Engine.Bypass(r.Context(), repo, r.Method, path, h.MaxArtifactBytes, func(response *http.Response) {
			for _, name := range []string{"Content-Type", "Content-Encoding"} {
				if value := response.Header.Get(name); value != "" {
					w.Header().Set(name, value)
				}
			}
			w.Header().Set("Content-Length", strconv.FormatInt(response.ContentLength, 10))
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusOK)
			if r.Method == http.MethodGet {
				if _, err := io.Copy(countWriter{ResponseWriter: w, count: &h.Served}, response.Body); err != nil {
					slog.Warn("bypass stream interrupted", "repository", name)
				}
			}
		})
		if limited(w, err) {
			return
		}
		switch {
		case errors.Is(err, core.ErrNotFound):
			http.NotFound(w, r)
		case errors.Is(err, cache.ErrBusy):
			busy(w)
		case err != nil:
			http.Error(w, "repository resource unavailable", http.StatusBadGateway)
		}
		return
	}
	entry, result, err := h.Engine.Resolve(r.Context(), repo, path)
	var file io.ReadCloser
	for attempt := 0; ; attempt++ {
		*cacheResult = result
		if limited(w, err) {
			return
		}
		if result == "stale" {
			w.Header().Set("Cache-Status", "Bandar; fwd=stale")
		}
		switch {
		case errors.Is(err, core.ErrNotFound) || entry.Status == http.StatusNotFound && err == nil:
			http.NotFound(w, r)
			return
		case errors.Is(err, cache.ErrBusy):
			busy(w)
			return
		case err != nil:
			slog.Warn("repository fetch failed", "repository", name)
			http.Error(w, "repository resource unavailable", http.StatusBadGateway)
			return
		}
		if !entry.SignedUntil.IsZero() && !time.Now().Before(entry.SignedUntil) {
			http.Error(w, "repository metadata expired", http.StatusBadGateway)
			return
		}
		file, err = h.Engine.Open(r.Context(), entry)
		if attempt == 0 && result != "stale" && (errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrIntegrity)) {
			if errors.Is(err, core.ErrIntegrity) {
				h.Engine.Stats.IntegrityFailures.Add(1)
			}
			entry, result, err = h.Engine.Repair(r.Context(), repo, path)
			continue
		}
		if err != nil {
			http.Error(w, "cached resource unavailable", http.StatusServiceUnavailable)
			return
		}
		break
	}
	defer file.Close()
	if !entry.SignedUntil.IsZero() && !time.Now().Before(entry.SignedUntil) {
		http.Error(w, "repository metadata expired", http.StatusBadGateway)
		return
	}
	content, ok := file.(io.ReadSeeker)
	if !ok {
		http.Error(w, "cached resource cannot be read", http.StatusInternalServerError)
		return
	}
	if registry {
		w.Header().Set("Docker-Content-Digest", "sha256:"+entry.Blob.Digest.Value)
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	if entry.ContentType != "" {
		w.Header().Set("Content-Type", entry.ContentType)
	}
	if entry.ContentEncoding != "" {
		w.Header().Set("Content-Encoding", entry.ContentEncoding)
	}
	if entry.ETag != "" {
		w.Header().Set("ETag", entry.ETag)
	}
	if result == "stale" {
		w.Header().Set("Cache-Control", "no-store")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	modified, _ := http.ParseTime(entry.LastModified)
	http.ServeContent(countWriter{ResponseWriter: w, count: &h.Served}, r, path, modified, content)
}

func busy(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "1")
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, "cache busy", http.StatusServiceUnavailable)
}

func parseRoute(r *http.Request) (string, string, bool) {
	const prefix = "/repositories/"
	if !strings.HasPrefix(r.URL.Path, prefix) || r.URL.RawQuery != "" || r.URL.ForceQuery || len(r.URL.Path) > 4096 {
		return "", "", false
	}
	if strings.Contains(strings.ToLower(r.URL.EscapedPath()), "%2f") {
		return "", "", false
	}
	name, path, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, prefix), "/")
	if !ok || name == "" {
		return "", "", false
	}
	for part := range strings.SplitSeq(path, "/") {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "\\%?#") {
			return "", "", false
		}
		for _, c := range part {
			if c < 32 || c == 127 {
				return "", "", false
			}
		}
	}
	return name, path, true
}

type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (w *statusWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.ResponseWriter.WriteHeader(status)
	if status >= 200 {
		w.status = status
		w.wroteHeader = true
	}
}

func (w *statusWriter) Write(p []byte) (int, error) {
	w.wroteHeader = true
	return w.ResponseWriter.Write(p)
}

type countWriter struct {
	http.ResponseWriter
	count *atomic.Uint64
}

func (w countWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	w.count.Add(uint64(n))
	return n, err
}

func (h *Handler) metrics(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	for name, repo := range h.Repositories {
		if m := repo.Metrics; m != nil {
			fmt.Fprintf(w, "bandar_repository_hits_total{repository=%q} %d\nbandar_repository_misses_total{repository=%q} %d\nbandar_repository_stale_total{repository=%q} %d\nbandar_repository_failures_total{repository=%q} %d\n", name, m.Hits.Load(), name, m.Misses.Load(), name, m.Stale.Load(), name, m.Failures.Load())
		}
	}
	s := &h.Engine.Stats
	fmt.Fprintf(w, "bandar_http_requests_total %d\nbandar_http_duration_seconds_total %f\nbandar_served_bytes_total %d\nbandar_cache_hits_total %d\nbandar_cache_misses_total %d\nbandar_coalesced_total %d\nbandar_upstream_requests_total %d\nbandar_fetch_failures_total %d\nbandar_revalidations_total %d\nbandar_downloaded_bytes_total %d\nbandar_storage_bytes %d\n", h.Requests.Load(), float64(h.DurationNanos.Load())/1e9, h.Served.Load(), s.Hits.Load(), s.Misses.Load(), s.Coalesced.Load(), s.Upstream.Load(), s.Failures.Load(), s.Revalidations.Load(), s.Downloaded.Load(), h.Usage())
	fmt.Fprintf(w, "bandar_active_downloads %d\nbandar_integrity_failures_total %d\nbandar_gc_runs_total %d\nbandar_gc_blobs_removed_total %d\n", h.Engine.ActiveDownloads(), s.IntegrityFailures.Load(), s.GarbageCollections.Load(), s.CollectedBlobs.Load())

}
