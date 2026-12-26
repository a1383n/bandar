package registry

import (
	"mime"
	"net/http"
	"strconv"
	"strings"
)

const installType = "application/vnd.npm.install-v1+json"
const installAccept = installType + ", application/json;q=0.8, */*;q=0.5"

// MetadataVariant maps client preferences to a bounded cache dimension.
func (a Adapter) MetadataVariant(accept string) string {
	if a.Name() != "npm" {
		return ""
	}
	var install, full float64
	for part := range strings.SplitSeq(accept, ",") {
		kind, params, err := mime.ParseMediaType(strings.TrimSpace(part))
		if err != nil {
			continue
		}
		q := 1.0
		if value, ok := params["q"]; ok {
			q, err = strconv.ParseFloat(value, 64)
			if err != nil || !(q >= 0 && q <= 1) {
				continue
			}
		}
		switch kind {
		case installType:
			install = q
		case "application/json":
			full = q
		}
	}
	if install > 0 && install >= full {
		return installType
	}
	return ""
}

// PublicTransport sends only known Accept values isolated by cache variant.
// It never forwards client identity.
type PublicTransport struct{ http.RoundTripper }

func (t PublicTransport) CloseIdleConnections() {
	if c, ok := t.RoundTripper.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}
func (t PublicTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Del("Cookie")
	r.Header.Del("Authorization")
	if r.Header.Get("Accept") != installAccept {
		r.Header.Set("Accept", "*/*")
	}
	res, err := t.RoundTripper.RoundTrip(r)
	if err != nil {
		return res, err
	}
	h := res.Header
	vary := h.Values("Vary")
	h.Del("Vary")
	for _, line := range vary {
		for key := range strings.SplitSeq(line, ",") {
			key = strings.TrimSpace(key)
			if strings.EqualFold(key, "Accept") {
				continue
			}
			if r.URL.Host == "codeload.github.com" && strings.EqualFold(key, "Authorization") {
				continue
			}
			h.Add("Vary", key)
		}
	}
	// The public npm CDN sets a bot-management cookie even on public cache hits.
	// Do not store or forward it. All other cookies still fail the engine check.
	if r.URL.Scheme == "https" && r.URL.Host == "registry.npmjs.org" {
		for directive := range strings.SplitSeq(h.Get("Cache-Control"), ",") {
			if strings.EqualFold(strings.TrimSpace(directive), "public") {
				cookies := h.Values("Set-Cookie")
				if len(cookies) == 1 && strings.HasPrefix(cookies[0], "__cf_bm=") {
					h.Del("Set-Cookie")
				}
				break
			}
		}
	}
	return res, nil
}
