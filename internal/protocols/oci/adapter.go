// Package oci implements the public, pull-only subset of Registry v2.
package oci

import (
	"context"
	"encoding/json"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/a1383n/bandar/internal/core"
)

const (
	component      = "[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*"
	manifest       = "application/vnd.oci.image.manifest.v1+json"
	index          = "application/vnd.oci.image.index.v1+json"
	dockerManifest = "application/vnd.docker.distribution.manifest.v2+json"
	dockerList     = "application/vnd.docker.distribution.manifest.list.v2+json"
	accept         = index + ", " + manifest + ", " + dockerList + ", " + dockerManifest
)

var (
	route  = regexp.MustCompile("^v2/(" + component + "(?:/" + component + ")*)/(manifests|blobs)/([^/]+)$")
	digest = regexp.MustCompile("^sha256:[a-f0-9]{64}$")
	tag    = regexp.MustCompile("^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$")
)

type Adapter struct{ MetadataTTL time.Duration }

func (Adapter) Name() string { return "docker" }

func (a Adapter) Policy(key core.CacheKey) core.CachePolicy {
	m := route.FindStringSubmatch(key.Path)
	if m != nil && len(m[1]) <= 255 {
		if digest.MatchString(m[3]) {
			return core.CachePolicy{Artifact: m[2] == "blobs", Mode: core.CacheImmutable, TTL: 365 * 24 * time.Hour, ExpectedDigest: core.Digest{Algorithm: "sha256", Value: m[3][7:]}}
		}
		if m[2] == "manifests" && tag.MatchString(m[3]) {
			return core.CachePolicy{Mode: core.CacheRevalidate, TTL: a.MetadataTTL}
		}
	}
	return core.CachePolicy{Mode: core.CacheReject}
}

func (Adapter) Metadata(path string) bool {
	m := route.FindStringSubmatch(path)
	return m != nil && m[2] == "manifests"
}

func (Adapter) IndexIntegrity(context.Context, string, func(string) ([]byte, error)) (core.Integrity, error) {
	return core.Integrity{}, nil
}

type descriptor struct {
	Digest string
	Size   *int64
}

func (d descriptor) valid() bool {
	return digest.MatchString(d.Digest) && d.Size != nil && *d.Size >= 0
}

func (Adapter) ValidateMetadata(_ context.Context, _ string, b []byte, _ func(string) ([]byte, error)) (time.Time, error) {
	var doc struct {
		SchemaVersion int
		Manifests     []descriptor
		Layers        []descriptor
		Config        *descriptor
	}
	if json.Unmarshal(b, &doc) != nil || doc.SchemaVersion != 2 || (doc.Manifests == nil) == (doc.Layers == nil) || (doc.Layers != nil) != (doc.Config != nil) {
		return time.Time{}, core.ErrIntegrity
	}
	if doc.Config != nil && !doc.Config.valid() {
		return time.Time{}, core.ErrIntegrity
	}
	for _, items := range [][]descriptor{doc.Manifests, doc.Layers} {
		for _, item := range items {
			if !item.valid() {
				return time.Time{}, core.ErrIntegrity
			}
		}
	}
	return time.Time{}, nil
}

// ResponseDigest binds tag responses to the registry's declared digest when present.
func (a Adapter) ResponseDigest(path string, h http.Header) (core.Digest, error) {
	if enc := h.Get("Content-Encoding"); enc != "" && !strings.EqualFold(enc, "identity") {
		return core.Digest{}, core.ErrIntegrity
	}
	if a.Metadata(path) {
		typ, _, err := mime.ParseMediaType(h.Get("Content-Type"))
		if err != nil || (typ != manifest && typ != index && typ != dockerManifest && typ != dockerList) {
			return core.Digest{}, core.ErrIntegrity
		}
	}
	if values := h.Values("Docker-Content-Digest"); len(values) > 0 {
		if len(values) != 1 || !digest.MatchString(values[0]) {
			return core.Digest{}, core.ErrIntegrity
		}
		return core.Digest{Algorithm: "sha256", Value: values[0][7:]}, nil
	}
	return core.Digest{}, nil
}
