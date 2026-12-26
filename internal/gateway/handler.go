package gateway

import (
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/a1383n/bandar/internal/cache"
	"github.com/a1383n/bandar/internal/core"
)

type Handler struct {
	renderOnce       sync.Once
	renderSlots      chan struct{}
	renderWaiting    atomic.Int32
	Monitor          Monitor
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
	h.Monitor.Active.Add(1)
	recorder := &statusWriter{ResponseWriter: w, status: 200}
	defer func() {
		elapsed := time.Since(start)
		h.Monitor.Active.Add(-1)
		h.Monitor.record(r.Method, recorder.status, elapsed)
		h.Requests.Add(1)
		h.DurationNanos.Add(uint64(elapsed))
	}()
	cacheResult := "none"
	h.serve(recorder, r, &cacheResult)
	if !h.AccessLog || !slog.Default().Enabled(r.Context(), slog.LevelInfo) {
		return
	}
	switch r.URL.Path {
	case "/healthz", "/readyz", "/metrics":
		return
	}
	// Log the public path only. RequestURI also contains query parameters.
	path := "[omitted]"
	if len(r.URL.Path) <= 4096 && len(r.URL.RawPath) <= 4096 {
		path = logField(r.URL.EscapedPath(), 4096)
	}
	host := r.Host
	if strings.ContainsAny(host, "/@?#\\") {
		host = "[omitted]"
	}
	slog.LogAttrs(r.Context(), slog.LevelInfo, "HTTP access",
		slog.String("method", logField(r.Method, 32)), slog.String("host", logField(host, 260)),
		slog.String("path", path), slog.String("repository", recorder.repository),
		slog.Int("status", recorder.status), slog.Float64("duration_ms", float64(time.Since(start))/float64(time.Millisecond)),
		slog.String("cache_result", cacheResult))
}

func logField(value string, limit int) string {
	if len(value) > limit {
		return "[omitted]"
	}
	return value
}

func (h *Handler) serve(w *statusWriter, r *http.Request, cacheResult *string) {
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
	case "/":
		h.home(w, r)
		return
	case "/healthz", "/readyz":
		w.WriteHeader(http.StatusOK)
		return
	case "/metrics":
		h.metrics(w)
		return
	}
	registry := strings.HasPrefix(r.URL.Path, "/v2/")
	var name, path, base string
	var ok bool
	host := r.Host
	if v, _, err := net.SplitHostPort(host); err == nil {
		host = v
	}
	if !registry {
		name, path, base, ok = h.repositoryRoute(r, host)
	} else {
		for n, repo := range h.Repositories {
			if repo.Protocol.Name() == "docker" && (repo.Host == "" || strings.EqualFold(repo.Host, host)) {
				name, path, ok = n, strings.TrimPrefix(r.URL.Path, "/"), r.URL.RawQuery == "" && !r.URL.ForceQuery && r.URL.RawPath == "" && len(r.URL.Path) <= 4096
				break
			}
		}
		if ok {
			w.Header().Set("Docker-Distribution-API-Version", "registry/2.0")
			if path == "v2/" {
				w.repository = name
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
	w.repository = name
	release, ok := h.Engine.ReadLease()
	if !ok {
		busy(w)
		return
	}
	defer release()
	if base != "" && repo.Protocol.Metadata(path) {
		if a, ok := repo.Protocol.(interface{ MetadataVariant(string) string }); ok {
			repo.MetadataVariant = a.MetadataVariant(strings.Join(r.Header.Values("Accept"), ","))
			w.Header().Add("Vary", "Accept")
		}
	}
	policy := repo.Protocol.Policy(core.CacheKey{Repository: repo.Identity, Path: path})
	if policy.Mode == core.CacheBypass {
		if base != "" {
			h.search(w, r, repo, path, cacheResult)
			return
		}
		*cacheResult = "bypass"
		if repo.Metrics != nil {
			repo.Metrics.Bypass.Add(1)
		}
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
				if _, err := io.Copy(countWriter{ResponseWriter: w, count: &h.Served, repo: repo.Metrics}, response.Body); err != nil {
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
			fetchFailed(w, r, name, err)
		}
		return
	}
	var entry core.CacheEntry
	var err error
	result := "none"
	if policy.Mode == core.CacheReject && base != "" {
		path, err = h.archiveAlias(r.Context(), &repo, path)
		if err == nil {
			policy = repo.Protocol.Policy(core.CacheKey{Repository: repo.Identity, Path: path})
		}
	}
	if err == nil {
		entry, result, err = h.Engine.Resolve(r.Context(), repo, path)
	}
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
			fetchFailed(w, r, name, err)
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
	if renderer, ok := repo.Protocol.(packageRenderer); ok && repo.Protocol.Metadata(path) {
		h.renderMetadata(w, r, renderer, path, base, file, repo.Metrics, result == "hit" || result == "stale")
		return
	}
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
	http.ServeContent(countWriter{ResponseWriter: w, count: &h.Served, repo: repo.Metrics, saved: *cacheResult == "hit" || *cacheResult == "stale"}, r, path, modified, content)
	if policy.Artifact && r.Method == http.MethodGet && w.status == http.StatusOK && w.written == entry.Blob.Size && !w.failed {
		if err := h.Engine.RecordDownload(r.Context(), entry); err != nil && r.Context().Err() == nil {
			slog.WarnContext(r.Context(), "download accounting failed", "repository", name)
		}
	}
}

func busy(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "1")
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, "cache busy", http.StatusServiceUnavailable)
}

// Named routes use a direct lookup. Custom prefixes are disjoint by
// configuration and the repository count is bounded at 256.
func (h *Handler) repositoryRoute(r *http.Request, host string) (string, string, string, bool) {
	full := r.URL.Path
	if !strings.HasPrefix(full, "/") {
		return "", "", "", false
	}
	var name, prefix, path string
	if n, suffix, named := splitNamedRoute(full); named {
		name, path = n, suffix
		repo := h.Repositories[name]
		_, packages := repo.Protocol.(packageRenderer)
		// Preserve named access for legacy npm and Composer host aliases.
		if repo.Path != "" || (!packages && repo.Host != "" && !strings.EqualFold(host, repo.Host)) {
			return "", "", "", false
		}
		prefix = full[:len(full)-len(path)]
	} else {
		first, _, _ := strings.Cut(full[1:], "/")
		switch first {
		case "admin", "healthz", "readyz", "metrics", "repositories", "v2":
			return "", "", "", false
		}
		for n, repo := range h.Repositories {
			if repo.Host != "" && !strings.EqualFold(host, repo.Host) {
				continue
			}
			mount := repo.Path
			if mount == "" {
				if _, packages := repo.Protocol.(packageRenderer); !packages || repo.Host == "" {
					continue
				}
				mount = "/"
			}
			if suffix, match := strings.CutPrefix(full, mount); match {
				name, prefix, path = n, mount, suffix
				break
			}
		}
		if name == "" {
			return "", "", "", false
		}
	}
	repo := h.Repositories[name]
	if renderer, ok := repo.Protocol.(packageRenderer); ok {
		return packageRoute(r, repo, renderer, host, name, prefix, path)
	}
	return name, path, "", validPath(r, path)
}

func splitNamedRoute(full string) (string, string, bool) {
	rest, ok := strings.CutPrefix(full, "/repositories/")
	if !ok {
		return "", "", false
	}
	name, path, ok := strings.Cut(rest, "/")
	return name, path, ok && name != ""
}

func validPath(r *http.Request, path string) bool {
	if r.URL.RawQuery != "" || r.URL.ForceQuery || len(r.URL.Path) > 4096 || strings.Contains(strings.ToLower(r.URL.EscapedPath()), "%2f") {
		return false
	}
	for part := range strings.SplitSeq(path, "/") {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "\\%?#") {
			return false
		}
		for _, c := range part {
			if c < 32 || c == 127 {
				return false
			}
		}
	}
	return true
}

type statusWriter struct {
	http.ResponseWriter
	repository  string
	status      int
	wroteHeader bool
	written     int64
	failed      bool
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
	n, err := w.ResponseWriter.Write(p)
	w.written += int64(n)
	w.failed = w.failed || err != nil || n != len(p)
	return n, err
}

type countWriter struct {
	http.ResponseWriter
	count *atomic.Uint64
	repo  *cache.RepositoryMetrics
	saved bool
}

func (w countWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	w.count.Add(uint64(n))
	if w.repo != nil {
		w.repo.Served.Add(uint64(n))
		if w.saved {
			w.repo.Saved.Add(uint64(n))
		}
	}
	return n, err
}

func fetchFailed(w http.ResponseWriter, r *http.Request, name string, err error) {
	slog.WarnContext(r.Context(), "repository fetch failed", "repository", name, "error", err)
	http.Error(w, "repository resource unavailable", http.StatusBadGateway)
}
