package registry

import (
	"net/http"
	"strings"
)

// PublicTransport fixes Accept and never sends client identity. Only these
// constant dimensions may be removed from Vary before shared-cache checks.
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
	r.Header.Set("Accept", "*/*")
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
