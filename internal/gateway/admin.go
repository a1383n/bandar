package gateway

import (
	"crypto/subtle"
	"errors"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/a1383n/bandar/internal/cache"
	"github.com/a1383n/bandar/internal/core"
)

func limited(w http.ResponseWriter, err error) bool {
	var limit *cache.RateLimit
	if !errors.As(err, &limit) {
		return false
	}
	if limit.RetryAfter != "" {
		w.Header().Set("Retry-After", limit.RetryAfter)
	}
	http.Error(w, "upstream rate limited", 429)
	return true
}

// ValidTarget applies public path restrictions to administrative operations.
func ValidTarget(protocol core.Protocol, path string) bool {
	if strings.ContainsAny(path, "?#%") {
		return false
	}
	_, _, ok := parseRoute(&http.Request{URL: &url.URL{Path: "/repositories/x/" + path}})
	if !ok {
		return false
	}
	mode := protocol.Policy(core.CacheKey{Path: path}).Mode
	return mode == core.CacheImmutable || mode == core.CacheRevalidate
}

var dashboard = template.Must(template.New("dashboard").Parse(`<!doctype html>
<meta charset="utf-8"><title>Bandar · Repositories</title>
<style>body{font:16px system-ui;margin:5%;color:#173447}table{border-collapse:collapse}td,th{text-align:left;padding:12px 20px;border-bottom:1px solid #cad8dd}th{background:#e6f4f2}</style>
<h1>Bandar</h1><p>Repository activity since startup · Storage {{.UsageBytes}} bytes</p>
<table><tr><th>Repository<th>Type<th>Host<th>Hits<th>Misses<th>Stale<th>Failures</tr>
{{range $name,$repo:=.Repositories}}<tr><td>{{$name}}<td>{{$repo.Protocol.Name}}<td>{{$repo.Host}}{{with $repo.Metrics}}<td>{{.Hits.Load}}<td>{{.Misses.Load}}<td>{{.Stale.Load}}<td>{{.Failures.Load}}{{end}}</tr>{{end}}</table>`))

func (h *Handler) UsageBytes() int64 { return h.Usage() }

func (h *Handler) admin(w http.ResponseWriter, r *http.Request) {
	addr, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(addr).IsLoopback() || h.AdminToken == "" || len(r.Header.Values("Forwarded")) > 0 || len(r.Header.Values("X-Forwarded-For")) > 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	user, password, ok := r.BasicAuth()
	if !ok || user != "admin" || subtle.ConstantTimeCompare([]byte(password), []byte(h.AdminToken)) != 1 {
		w.Header().Set("WWW-Authenticate", `Basic realm="Bandar"`)
		http.Error(w, "unauthorized", 401)
		return
	}
	if r.URL.Path == "/admin/" && r.Method == "GET" {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
		if err := dashboard.Execute(w, h); err != nil {
			http.Error(w, "dashboard unavailable", 500)
		}
		return
	}
	if r.Method != "POST" || r.Header.Get("X-Bandar-Admin") != "1" || r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
		http.Error(w, "invalid control request", 400)
		return
	}
	q := r.URL.Query()
	repo, ok := h.Repositories[q.Get("repo")]
	path := q.Get("path")
	if !ok || !ValidTarget(repo.Protocol, path) {
		http.Error(w, "invalid target", 400)
		return
	}
	switch r.URL.Path {
	case "/admin/refresh":
		err = h.Engine.Refresh(r.Context(), repo, path)
	case "/admin/invalidate":
		err = h.Engine.Invalidate(r.Context(), repo, path)
	default:
		http.NotFound(w, r)
		return
	}
	if limited(w, err) {
		return
	}
	switch {
	case errors.Is(err, cache.ErrBusy):
		busy(w)
	case errors.Is(err, core.ErrNotFound):
		http.NotFound(w, r)
	case err != nil:
		http.Error(w, "cache operation failed", 502)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
