package gateway

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/a1383n/bandar/internal/cache"
	"github.com/a1383n/bandar/internal/core"
)

type packageRenderer interface {
	MetadataLimit() int64
	Render(string, []byte, string) ([]byte, error)
	SearchURL(string) (*url.URL, error)
}

func packageRoute(r *http.Request, repo cache.Repository, renderer packageRenderer, host, name, prefix, path string) (string, string, string, bool) {
	host = strings.Trim(host, "[]")
	invalid := func() (string, string, string, bool) { return "", "", "", false }
	if len(path) > 4096 || r.URL.ForceQuery || !strings.HasPrefix(r.URL.Path, "/") {
		return invalid()
	}
	if r.URL.RawPath != "" {
		raw := strings.TrimPrefix(r.URL.EscapedPath(), prefix)
		raw = strings.ReplaceAll(strings.ReplaceAll(raw, "%40", "@"), "%2F", "/")
		if repo.Protocol.Name() != "npm" || !strings.HasPrefix(path, "@") || strings.ReplaceAll(raw, "%2f", "/") != path {
			return invalid()
		}
	}
	if r.URL.RawQuery != "" {
		path += "?" + r.URL.RawQuery
		if _, err := renderer.SearchURL(path); err != nil {
			return invalid()
		}
	}
	base := strings.TrimRight(repo.PublicURL, "/")
	if base != "" {
		return name, path, base + "/", true
	}
	trusted := strings.EqualFold(host, "localhost") || repo.Host != "" && strings.EqualFold(host, repo.Host)
	if ip := net.ParseIP(host); ip != nil {
		trusted = ip.IsLoopback()
		if addr, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr); ok && addr.IP.Equal(ip) {
			trusted = true
		}
	}
	if !trusted || strings.ContainsAny(r.Host, "/@?#\\") {
		return invalid()
	}
	scheme := "http://"
	if r.TLS != nil {
		scheme = "https://"
	}
	return name, path, scheme + r.Host + prefix, true
}

// Keep large JSON buffers bounded independently of upstream concurrency.
func (h *Handler) acquireRender(ctx context.Context) bool {
	h.renderOnce.Do(func() { h.renderSlots = make(chan struct{}, 4) })
	select {
	case h.renderSlots <- struct{}{}:
		return true
	default:
	}
	waiting := h.renderWaiting.Add(1)
	defer h.renderWaiting.Add(-1)
	if int(waiting) > h.Engine.QueueLimit {
		return false
	}
	timer := time.NewTimer(h.Engine.QueueTimeout)
	defer timer.Stop()
	select {
	case h.renderSlots <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	case <-timer.C:
		return false
	}
}

func (h *Handler) renderMetadata(w http.ResponseWriter, r *http.Request, a packageRenderer, path, base string, file io.Reader, m *cache.RepositoryMetrics) {
	if !h.acquireRender(r.Context()) {
		busy(w)
		return
	}
	defer func() { <-h.renderSlots }()
	data, err := io.ReadAll(io.LimitReader(file, a.MetadataLimit()+1))
	if err == nil {
		data, err = a.Render(path, data, base)
	}
	if err != nil {
		http.Error(w, "invalid registry metadata", 502)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(countWriter{ResponseWriter: w, count: &h.Served, repo: m}, r, "", time.Time{}, bytes.NewReader(data))
}

func (h *Handler) search(w http.ResponseWriter, r *http.Request, repo cache.Repository, path string, result *string) {
	*result = "bypass"
	if repo.Metrics != nil {
		repo.Metrics.Bypass.Add(1)
	}
	err := h.Engine.Bypass(r.Context(), repo, http.MethodGet, path, min(h.MaxArtifactBytes, 2<<20), func(res *http.Response) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodGet {
			io.Copy(countWriter{ResponseWriter: w, count: &h.Served, repo: repo.Metrics}, res.Body)
		}
	})
	if errors.Is(err, cache.ErrBusy) {
		busy(w)
		return
	}
	if errors.Is(err, core.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil && !limited(w, err) {
		http.Error(w, "search unavailable", 502)
	}
}

// Resolve aliases before the archive lookup so both routes share one fill,
// integrity policy, download history and repair path.
func (h *Handler) archiveAlias(ctx context.Context, repo cache.Repository, path string) (string, error) {
	a, ok := repo.Protocol.(interface {
		MetadataLimit() int64
		ArchiveMetadata(string) (string, bool)
		ArchiveAlias(string, []byte) (string, error)
	})
	if !ok {
		return "", core.ErrNotFound
	}
	meta, ok := a.ArchiveMetadata(path)
	if !ok {
		return "", core.ErrNotFound
	}
	entry, result, err := h.Engine.Resolve(ctx, repo, meta)
	if err != nil {
		return "", err
	}
	if entry.Status == http.StatusNotFound {
		return "", core.ErrNotFound
	}
	if !h.acquireRender(ctx) {
		return "", cache.ErrBusy
	}
	defer func() { <-h.renderSlots }()
	f, err := h.Engine.Open(ctx, entry)
	if result != "stale" && (errors.Is(err, core.ErrNotFound) || errors.Is(err, core.ErrIntegrity)) {
		entry, _, err = h.Engine.Repair(ctx, repo, meta)
		if err != nil {
			return "", err
		}
		if entry.Status == http.StatusNotFound {
			return "", core.ErrNotFound
		}
		f, err = h.Engine.Open(ctx, entry)
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, a.MetadataLimit()+1))
	if err != nil {
		return "", err
	}
	return a.ArchiveAlias(path, data)
}
