package npm

import (
	"encoding/base64"
	"encoding/hex"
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
	for _, token := range strings.Fields(s) {
		alg, v, _ := strings.Cut(token, "-")
		if alg != "sha512" && alg != "sha256" {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(v)
		if err != nil || alg == "sha512" && len(b) != 64 || alg == "sha256" && len(b) != 32 {
			return best, registry.Invalid
		}
		if best.Algorithm == "" || alg == "sha512" {
			best = core.Digest{Algorithm: alg, Value: hex.EncodeToString(b)}
		}
	}
	if best.Algorithm == "" && !strings.HasPrefix(s, "sha1-") {
		return best, registry.Invalid
	}
	return best, nil
}

func (Format) Rewrite(obj registry.Object, path, base string, link registry.Link) error {
	versions, ok := obj["versions"].(registry.Object)
	if !ok || obj["name"] != path {
		return registry.Invalid
	}
	for _, item := range versions {
		v, _ := item.(registry.Object)
		dist, _ := v["dist"].(registry.Object)
		raw, _ := dist["tarball"].(string)
		if raw == "" {
			continue
		}
		integrity, _ := dist["integrity"].(string)
		d, err := digest(integrity)
		if err != nil {
			return err
		}
		dist["tarball"] = link(raw, d)
	}
	return nil
}
