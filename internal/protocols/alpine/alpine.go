// Package alpine provides a transparent read-only apk repository policy.
// The apk client authenticates the unchanged index and package bytes.
package alpine

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/a1383n/bandar/internal/core"
)

type Adapter struct{ MetadataTTL time.Duration }

func (Adapter) Name() string { return "alpine" }

// Transport fixes the CDN's Origin variant to the anonymous apk request.
// Preserve all other Vary fields for the shared cache's normal checks.
type Transport struct{ http.RoundTripper }

func (t Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Del("Origin")
	res, err := t.RoundTripper.RoundTrip(r)
	if err != nil {
		return res, err
	}
	// apk expects the exact signed representation, including for large
	// indexes that bypass the engine's buffered metadata checks.
	if res.StatusCode == http.StatusOK {
		for _, encoding := range res.Header.Values("Content-Encoding") {
			if !strings.EqualFold(strings.TrimSpace(encoding), "identity") {
				res.Body.Close()
				return nil, errors.New("unexpected Alpine content encoding")
			}
		}
	}
	values := res.Header.Values("Vary")
	// The Alpine CDN can return versioned packages with days of Age but
	// no freshness lifetime. In that case the 24h heuristic starts at
	// receipt. Never discount age on indexes or explicit cache directives.
	if res.StatusCode == http.StatusOK && strings.HasSuffix(req.URL.Path, ".apk") &&
		len(res.Header.Values("Cache-Control")) == 0 && len(res.Header.Values("Expires")) == 0 &&
		len(res.Header.Values("Age")) == 1 {
		if _, err := strconv.ParseUint(res.Header.Get("Age"), 10, 63); err == nil {
			res.Header.Del("Age")
		}
	}
	res.Header.Del("Vary")
	for _, line := range values {
		for field := range strings.SplitSeq(line, ",") {
			if !strings.EqualFold(strings.TrimSpace(field), "Origin") {
				res.Header.Add("Vary", field)
			}
		}
	}
	return res, nil
}

func (t Transport) CloseIdleConnections() {
	if c, ok := t.RoundTripper.(interface{ CloseIdleConnections() }); ok {
		c.CloseIdleConnections()
	}
}

// The configured origin may already include the branch or component.
// Keep architecture and package names independent of a release-specific list.
var segment = regexp.MustCompile(`^[a-zA-Z0-9_+][a-zA-Z0-9_+.~-]*$`)

func (a Adapter) Policy(key core.CacheKey) core.CachePolicy {
	reject := core.CachePolicy{Mode: core.CacheReject}
	if key.Query != "" || len(key.Path) > 4096 || !strings.Contains(key.Path, "/") {
		return reject
	}
	var file string
	for part := range strings.SplitSeq(key.Path, "/") {
		if len(part) > 255 || !segment.MatchString(part) {
			return reject
		}
		file = part
	}
	switch file {
	case "APKINDEX.tar.gz", "Packages.adb":
		return core.CachePolicy{Mode: core.CacheRevalidate, TTL: a.MetadataTTL}
	default:
		if strings.HasSuffix(file, ".apk") {
			return core.CachePolicy{Artifact: true, Mode: core.CacheRevalidate, TTL: 24 * time.Hour}
		}
		return reject
	}
}

// Metadata selects the engine's buffered verification path. Index freshness
// is handled by Policy so even large signed indexes can stream unchanged.
func (Adapter) Metadata(string) bool { return false }

func (Adapter) IndexIntegrity(context.Context, string, func(string) ([]byte, error)) (core.Integrity, error) {
	return core.Integrity{}, nil
}

func (Adapter) ValidateMetadata(context.Context, string, []byte, func(string) ([]byte, error)) (time.Time, error) {
	return time.Time{}, nil
}
