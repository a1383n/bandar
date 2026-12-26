package npm

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/a1383n/bandar/internal/core"
	"github.com/a1383n/bandar/internal/protocols/registry"
)

type Format struct{}

func (Format) Name() string          { return "npm" }
func (Format) Search() string        { return "-/v1/search" }
func (Format) Archive(*url.URL) bool { return false }

var name = regexp.MustCompile(`^(@[a-zA-Z0-9_~-][a-zA-Z0-9_.~-]*/)?[a-zA-Z0-9_~][a-zA-Z0-9_.~-]*$`)

func (Format) Metadata(path string) bool { return len(path) <= 214 && name.MatchString(path) }

func digest(s string) (core.Digest, error) {
	if s == "" {
		return core.Digest{}, nil
	}
	var best core.Digest
	var legacy bool
	seen := make(map[string]string)
	for _, token := range strings.Fields(s) {
		alg, v, _ := strings.Cut(token, "-")
		if alg != "sha512" && alg != "sha256" && alg != "sha1" {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(v)
		if err != nil || alg == "sha512" && len(b) != 64 || alg == "sha256" && len(b) != 32 || alg == "sha1" && len(b) != 20 {
			return best, fmt.Errorf("%w: malformed dist.integrity digest", registry.Invalid)
		}
		if prev, ok := seen[alg]; ok && prev != v {
			return best, fmt.Errorf("%w: conflicting dist.integrity digests", registry.Invalid)
		}
		seen[alg] = v
		// Preserve legacy fields for npm, without granting digest-based fallback.
		if alg == "sha1" {
			legacy = true
			continue
		}
		if best.Algorithm == "" || alg == "sha512" {
			best = core.Digest{Algorithm: alg, Value: hex.EncodeToString(b)}
		}
	}
	if best.Algorithm == "" && !legacy {
		return best, fmt.Errorf("%w: no supported dist.integrity digest", registry.Invalid)
	}
	return best, nil
}

func (Format) Rewrite(obj registry.Object, path, base string, link registry.Link) error {
	versions, ok := obj["versions"].(registry.Object)
	if !ok {
		return fmt.Errorf("%w: missing or invalid versions object", registry.Invalid)
	}
	if obj["name"] != path {
		return fmt.Errorf("%w: package name mismatch", registry.Invalid)
	}
	for _, item := range versions {
		v, _ := item.(registry.Object)
		dist, _ := v["dist"].(registry.Object)
		raw, _ := dist["tarball"].(string)
		if raw == "" {
			continue
		}
		integrity, _ := dist["integrity"].(string)
		if _, present := dist["integrity"]; present && integrity == "" {
			return fmt.Errorf("%w: empty or non-string dist.integrity", registry.Invalid)
		}
		d, err := digest(integrity)
		if err != nil {
			return err
		}
		dist["tarball"] = link(raw, d)
	}
	return nil
}

// ArchiveMetadata identifies the package to consult, never a download target.
func (f Format) ArchiveMetadata(path string) (string, bool) {
	pkg, file, ok := strings.Cut(path, "/-/")
	if !ok || !f.Metadata(pkg) || strings.ContainsAny(file, "/\\%?#") || strings.Contains(file, "..") {
		return "", false
	}
	name := pkg[strings.LastIndexByte(pkg, '/')+1:]
	version, ok := strings.CutPrefix(file, name+"-")
	if !ok {
		return "", false
	}
	version, ok = strings.CutSuffix(version, ".tgz")
	return pkg, ok && version != ""
}
