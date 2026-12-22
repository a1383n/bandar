package gateway

import (
	"bytes"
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
	Render(string, []byte, string) ([]byte, error)
	SearchURL(string) (*url.URL, error)
}

func (h *Handler) packageRoute(r *http.Request) (string, string, string, bool) {
	host := r.Host
	if v, _, err := net.SplitHostPort(host); err == nil {
		host = v
	}
	host = strings.Trim(host, "[]")
	path := strings.TrimPrefix(r.URL.Path, "/")
	name, prefix := "", "/"
	if rest, ok := strings.CutPrefix(path, "repositories/"); ok {
		var found bool
		name, path, found = strings.Cut(rest, "/")
		if !found {
			return "", "", "", false
		}
		prefix += "repositories/" + name + "/"
	} else {
		for n, repo := range h.Repositories {
			if repo.Host != "" && strings.EqualFold(host, repo.Host) {
				name = n
				break
			}
		}
	}
	repo := h.Repositories[name]
	renderer, ok := repo.Protocol.(packageRenderer)
	if !ok {
		return "", "", "", false
	}
	invalid := func() (string, string, string, bool) { return "", "", "", true }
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

func (h *Handler) renderMetadata(w http.ResponseWriter, r *http.Request, a packageRenderer, path, base string, file io.Reader, m *cache.RepositoryMetrics) {
	active := h.rendering.Add(1)
	defer h.rendering.Add(-1)
	if active > 4 {
		busy(w)
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, (16<<20)+1))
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
