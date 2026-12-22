package composer

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/a1383n/bandar/internal/core"
	"github.com/a1383n/bandar/internal/protocols/registry"
)

func TestDistPolicy(t *testing.T) {
	origin, _ := url.Parse("https://repo.packagist.org")
	a := registry.Adapter{Format: Format{}, Origin: origin}
	u, err := a.SearchURL("search.json?q=test")
	if err != nil || u.Host != "packagist.org" {
		t.Fatal(u, err)
	}
	sha := strings.Repeat("a", 40)
	first, _ := http.NewRequest("GET", "https://api.github.com/repos/a/b/zipball/"+sha, nil)
	if !a.Archive(first.URL) {
		t.Fatal("expected GitHub zip")
	}
	for _, tc := range []struct {
		destination string
		valid       bool
	}{
		{"https://codeload.github.com/a/b/legacy.zip/" + sha, true},
		{"https://codeload.github.com/a/c/legacy.zip/" + sha, false},
		{"https://example.org/a/b/legacy.zip/" + sha, false},
	} {
		r, _ := http.NewRequest("GET", tc.destination, nil)
		if (Redirect(r, []*http.Request{first}) == nil) != tc.valid {
			t.Error(tc.destination)
		}
	}
	if !a.Metadata("p2/a/b~dev.json") {
		t.Fatal("dev metadata")
	}
	body := []byte(`{"packages":{"a/b":[{"source":{"url":"https://example.org"},"dist":{"url":"https://invalid.example/file.zip"}}]}}`)
	p := "p2/a/b.json"
	rendered, err := a.Render(p, body, "/")
	if err != nil || strings.Contains(string(rendered), "source") {
		t.Fatal(string(rendered), err)
	}
	_, tail, _ := strings.Cut(string(rendered), `"url":"/`)
	path, _, _ := strings.Cut(tail, `"`)
	if a.Policy(core.CacheKey{Path: path}).Mode != core.CacheRevalidate {
		t.Fatal("unverified archive must revalidate")
	}
	if _, err := a.Target(path, func(string) ([]byte, error) { return body, nil }); err == nil {
		t.Fatal("unapproved destination")
	}
}
