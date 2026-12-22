package composer

import (
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/a1383n/bandar/internal/core"
	"github.com/a1383n/bandar/internal/protocols/registry"
)

type Format struct{}

// The official Packagist index and search API use different hosts.
func (Format) SearchOrigin(u *url.URL) {
	if u.Scheme == "https" && u.Host == "repo.packagist.org" && u.Path == "/search.json" {
		u.Host = "packagist.org"
	}
}

func (Format) Name() string   { return "composer" }
func (Format) Search() string { return "search.json" }

var p2 = regexp.MustCompile(`^p2/([a-z0-9][a-z0-9_.-]*/[a-z0-9][a-z0-9_.-]*)(~dev)?\.json$`)
var github = regexp.MustCompile(`^/repos/([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)/zipball/([a-fA-F0-9]{40})$`)

func (Format) Metadata(path string) bool {
	return path == "packages.json" || len(path) < 512 && p2.MatchString(path)
}
func (Format) Archive(u *url.URL) bool {
	return u.Host == "api.github.com" && github.MatchString(u.Path)
}

// Permit only the codeload redirect for the same GitHub repository and commit.
func Redirect(req *http.Request, via []*http.Request) error {
	first := via[0].URL
	u := req.URL
	if len(via) < 5 && u.Scheme == first.Scheme && u.Host == first.Host && u.User == nil && first.Host != "api.github.com" {
		return nil
	}
	m := github.FindStringSubmatch(first.Path)
	if len(via) == 1 && first.Host == "api.github.com" && first.Scheme == "https" && m != nil && u.User == nil && u.Scheme == "https" && u.Host == "codeload.github.com" && u.Path == "/"+m[1]+"/legacy.zip/"+m[2] && u.RawPath == "" && u.RawQuery == "" {
		return nil
	}
	return errors.New("invalid archive redirect")
}

func (Format) Rewrite(obj registry.Object, path, base string, link registry.Link) error {
	if path == "packages.json" {
		if _, ok := obj["metadata-url"].(string); !ok {
			return registry.Invalid
		}
		clear(obj)
		obj["packages"] = registry.Object{}
		obj["metadata-url"] = base + "p2/%package%.json"
		obj["search"] = base + "search.json?q=%query%&type=%type%"
		return nil
	}
	m := p2.FindStringSubmatch(path)
	if m == nil {
		return registry.Invalid
	}
	packages, ok := obj["packages"].(registry.Object)
	if !ok {
		return registry.Invalid
	}
	for pkg, items := range packages {
		if !strings.EqualFold(pkg, m[1]) {
			return registry.Invalid
		}
		versions, ok := items.([]any)
		if !ok {
			return registry.Invalid
		}
		for _, item := range versions {
			v, ok := item.(registry.Object)
			if !ok {
				return registry.Invalid
			}
			// A failed dist download must not trigger a direct VCS checkout.
			delete(v, "source")
			dist, _ := v["dist"].(registry.Object)
			if raw, _ := dist["url"].(string); raw != "" {
				dist["url"] = link(raw, core.Digest{})
			}
		}
	}
	return nil
}
