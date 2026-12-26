// Package registry implements shared JSON registry and archive-link handling.
package registry

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/a1383n/bandar/internal/core"
)

type Object = map[string]any
type Link func(string, core.Digest) string
type Format interface {
	Name() string
	Metadata(string) bool
	Rewrite(Object, string, string, Link) error
	Archive(*url.URL) bool
	Search() string
}
type Adapter struct {
	MaxTTL           time.Duration
	MaxMetadataBytes int64
	Format
	Origin *url.URL
	TTL    time.Duration
}

var Invalid = errors.New("invalid registry representation")

const prefix = "-/bandar/"

// MetadataLimit bounds the original JSON separately from generated links.
func (a Adapter) MetadataLimit() int64 {
	if a.Name() == "npm" {
		if a.MaxMetadataBytes > 0 {
			return a.MaxMetadataBytes
		}
		return 64 << 20
	}
	return 16 << 20
}

func (a Adapter) Policy(k core.CacheKey) core.CachePolicy {
	if a.Metadata(k.Path) {
		policy := core.CachePolicy{Mode: core.CacheRevalidate, TTL: a.TTL}
		if a.Name() == "npm" {
			policy.Gzip = true
			policy.MaxTTL = a.MaxTTL
			if k.Variant == installType {
				policy.Accept = installAccept
			}
		}
		return policy
	}
	if strings.HasPrefix(k.Path, a.Search()+"?") {
		return core.CachePolicy{Mode: core.CacheBypass}
	}
	if _, d, ok := a.parse(k.Path); ok {
		if d.Algorithm != "" {
			return core.CachePolicy{Artifact: true, Mode: core.CacheImmutable, TTL: 365 * 24 * time.Hour, ExpectedDigest: d}
		}
		return core.CachePolicy{Artifact: true, Mode: core.CacheRevalidate, TTL: a.TTL}
	}
	return core.CachePolicy{Mode: core.CacheReject}
}

func (a Adapter) IndexIntegrity(context.Context, string, func(string) ([]byte, error)) (core.Integrity, error) {
	return core.Integrity{}, nil
}
func (a Adapter) ValidateMetadata(_ context.Context, path string, b []byte, _ func(string) ([]byte, error)) (time.Time, error) {
	_, err := a.Render(path, b, "/")
	return time.Time{}, err
}

func (a Adapter) Render(path string, b []byte, base string) ([]byte, error) {
	obj, err := a.decode(b)
	if err != nil {
		return nil, err
	}
	budget := 16 << 20
	err = a.Rewrite(obj, path, base, func(raw string, d core.Digest) string {
		if budget < 0 {
			return ""
		}
		link := base + a.link(path, raw, d)
		budget -= len(link)
		return link
	})
	if budget < 0 {
		return nil, Invalid
	}
	if err != nil {
		return nil, err
	}
	return json.Marshal(obj)
}

func (a Adapter) decode(b []byte) (Object, error) {
	var obj Object
	if int64(len(b)) > a.MetadataLimit() {
		return nil, fmt.Errorf("%w: metadata exceeds size limit", Invalid)
	}
	if !json.Valid(b) {
		return nil, fmt.Errorf("%w: malformed JSON", Invalid)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if dec.Decode(&obj) != nil || obj == nil {
		return nil, fmt.Errorf("%w: expected JSON object", Invalid)
	}
	return obj, nil
}

// Links bind one archive URL and checksum to a particular metadata resource.
// Neither the client nor a cached link can choose an outbound URL.
func (a Adapter) link(path, raw string, d core.Digest) string {
	ext := ".tgz"
	if a.Name() == "composer" {
		ext = ".zip"
	}
	return fmt.Sprintf("%s%s/%x/file%s%s%s", prefix, base64.RawURLEncoding.EncodeToString([]byte(path)), sha256.Sum256([]byte(raw)), d.Algorithm, d.Value, ext)
}
func (a Adapter) parse(path string) (string, core.Digest, bool) {
	var d core.Digest
	if !strings.HasPrefix(path, prefix) {
		return "", d, false
	}
	fields := strings.Split(strings.TrimPrefix(path, prefix), "/")
	if len(fields) != 3 || len(fields[1]) != 64 {
		return "", d, false
	}
	if _, err := hex.DecodeString(fields[1]); err != nil {
		return "", d, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(fields[0])
	if err != nil || !a.Metadata(string(raw)) {
		return "", d, false
	}
	ext := ".tgz"
	if a.Name() == "composer" {
		ext = ".zip"
	}
	filename, ok := strings.CutPrefix(fields[2], "file")
	if !ok {
		return "", d, false
	}
	part, ok := strings.CutSuffix(filename, ext)
	if !ok {
		return "", d, false
	}
	if part != "" {
		if len(part) < 6 {
			return "", d, false
		}
		d = core.Digest{Algorithm: part[:6], Value: part[6:]}
		data, err := hex.DecodeString(d.Value)
		if err != nil || !(d.Algorithm == "sha512" && len(data) == 64 || d.Algorithm == "sha256" && len(data) == 32) {
			return "", d, false
		}
	}
	return string(raw), d, true
}

func (a Adapter) InstallVariant() string {
	if a.Name() == "npm" {
		return installType
	}
	return ""
}

func (a Adapter) ArchiveSource(path string) string {
	meta, _, _ := a.parse(path)
	return meta
}

func (a Adapter) upstream(path string) *url.URL {
	u := *a.Origin
	u.Path = strings.TrimSuffix(u.Path, "/") + "/" + path
	u.RawPath = ""
	return &u
}
func (a Adapter) Target(path string, peer func(string) ([]byte, error)) (*url.URL, error) {
	if a.Metadata(path) {
		return a.upstream(path), nil
	}
	meta, _, ok := a.parse(path)
	if !ok {
		return nil, Invalid
	}
	b, err := peer(meta)
	if err != nil {
		return nil, err
	}
	obj, err := a.decode(b)
	if err != nil {
		return nil, err
	}
	var target *url.URL
	err = a.Rewrite(obj, meta, "/", func(raw string, d core.Digest) string {
		if path == a.link(meta, raw, d) {
			u, e := a.upstream("").Parse(raw)
			if e == nil && a.allowed(u) {
				target = u
			}
		}
		return raw
	})
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, fmt.Errorf("%w: no permitted archive matches the requested link", Invalid)
	}
	return target, nil
}

func (a Adapter) allowed(u *url.URL) bool {
	if u.User != nil || u.Fragment != "" || u.RawQuery != "" || u.RawPath != "" || strings.ContainsAny(u.Path, "\\%") || strings.Contains(u.Path, "..") {
		return false
	}
	if u.Scheme == a.Origin.Scheme && u.Host == a.Origin.Host && strings.HasPrefix(u.Path, strings.TrimSuffix(a.Origin.Path, "/")+"/") {
		return true
	}
	return u.Scheme == "https" && a.Archive(u)
}

func (a Adapter) SearchURL(path string) (*url.URL, error) {
	route, q, ok := strings.Cut(path, "?")
	if !ok || route != a.Search() || len(q) > 2048 {
		return nil, Invalid
	}
	values, err := url.ParseQuery(q)
	if err != nil || len(values) == 0 {
		return nil, Invalid
	}
	for key, v := range values {
		if len(v) != 1 || len(v[0]) > 512 {
			return nil, Invalid
		}
		switch key {
		case "text", "size", "from", "quality", "popularity", "maintenance", "q", "type", "page", "per_page", "tags", "fields", "objects", "format", "name_only":
		default:
			return nil, Invalid
		}
	}
	u := a.upstream(route)
	if search, ok := a.Format.(interface{ SearchOrigin(*url.URL) }); ok {
		search.SearchOrigin(u)
	}
	u.RawQuery = values.Encode()
	return u, nil
}

func (a Adapter) ArchiveMetadata(path string) (string, bool) {
	format, ok := a.Format.(interface{ ArchiveMetadata(string) (string, bool) })
	if !ok {
		return "", false
	}
	return format.ArchiveMetadata(path)
}

// ArchiveAlias converts a lockfile path into the same identifier as Render.
// The upstream metadata must explicitly name this archive on the configured origin.
func (a Adapter) ArchiveAlias(path string, data []byte) (string, error) {
	meta, ok := a.ArchiveMetadata(path)
	if !ok {
		return "", core.ErrNotFound
	}
	obj, err := a.decode(data)
	if err != nil {
		return "", err
	}
	want := a.upstream(path)
	base := a.upstream("")
	var match string
	var conflict bool
	err = a.Rewrite(obj, meta, "/", func(raw string, d core.Digest) string {
		u, err := base.Parse(raw)
		if err == nil && u.Scheme == want.Scheme && u.Host == want.Host && u.Path == want.Path && !u.ForceQuery && a.allowed(u) {
			id := a.link(meta, raw, d)
			if match != "" && match != id {
				conflict = true
			}
			match = id
		}
		return raw
	})
	if err != nil {
		return "", err
	}
	if conflict {
		return "", fmt.Errorf("%w: ambiguous archive path", Invalid)
	}
	if match == "" {
		return "", core.ErrNotFound
	}
	return match, nil
}
