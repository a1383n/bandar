package gateway

import (
	"net/http"
	"net/url"
	"testing"
)

func FuzzRepositoryRoute(f *testing.F) {
	f.Add("pool/main/pkg.deb")
	f.Add("dists/stable/main/binary-amd64/Packages.gz")
	f.Fuzz(func(t *testing.T, path string) {
		u := &url.URL{Path: "/repositories/test/" + path}
		name, got, _, ok := (&Handler{}).repositoryRoute(&http.Request{URL: u}, "localhost")
		if !ok {
			return
		}
		if name != "test" || got != path {
			t.Fatal("repository route changed")
		}
		parsed, err := url.Parse(u.String())
		if err != nil || parsed.Path != u.Path || parsed.RawQuery != "" {
			t.Fatal("path did not round trip")
		}
	})
}
