package oci

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/a1383n/bandar/internal/upstream"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAnonymousPull(t *testing.T) {
	base := upstream.Client(false, 1)
	calls := 0
	base.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		res := &http.Response{StatusCode: 200, Body: http.NoBody, Header: make(http.Header), Request: r}
		auth := r.Header.Get("Authorization")
		if calls != 3 && auth != "" {
			t.Fatal("leaked authorization")
		}
		switch calls {
		case 1:
			res.StatusCode = 401
			res.Header.Set("WWW-Authenticate", `Bearer realm="https://auth.docker.io/token",service="registry.docker.io"`)
		case 2:
			if r.URL.Host != "auth.docker.io" || r.URL.Query().Get("scope") != "repository:library/test:pull" {
				t.Fatal("unsafe token request")
			}
			res.Body = io.NopCloser(strings.NewReader(`{"token":"example"}`))
		case 3:
			if auth != "Bearer example" || r.URL.Host != hub {
				t.Fatal("missing scoped retry")
			}
			res.StatusCode = 307
			res.Header.Set("Location", "https://production.cloudflare.docker.com/file")
		case 4:
			if r.URL.Host != "production.cloudflare.docker.com" {
				t.Fatal("unexpected redirect")
			}
			res.StatusCode = 307
			res.Header.Set("Location", "https://untrusted.invalid/file")
		default:
			t.Fatal("unexpected request")
		}
		return res, nil
	})
	res, err := Client(base).Get("https://" + hub + "/v2/library/test/blobs/sha256:" + strings.Repeat("a", 64))
	if err == nil {
		res.Body.Close()
		t.Fatal("accepted untrusted redirect")
	}
	if calls != 4 {
		t.Fatal(calls, err)
	}
}

func TestScopedTokenCache(t *testing.T) {
	base := upstream.Client(false, 1)
	issued := 0
	base.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		res := &http.Response{StatusCode: 200, Body: http.NoBody, Header: make(http.Header)}
		if r.URL.Path == "/token" {
			issued++
			if r.URL.Query().Get("scope") != "repository:team/app:pull" {
				t.Fatal("unexpected scope")
			}
			res.Body = io.NopCloser(strings.NewReader(`{"access_token":"example","expires_in":120}`))
		} else if strings.Contains(r.URL.Path, "other") {
			if r.Header.Get("Authorization") != "" {
				t.Fatal("token leaked across repositories")
			}
			res.StatusCode = 401
			res.Header.Set("WWW-Authenticate", `Bearer realm="https://external.invalid/token"`)
		} else if r.Header.Get("Authorization") != "Bearer example" {
			res.StatusCode = 401
			res.Header.Set("WWW-Authenticate", `Bearer realm="https://registry.example/token",service="registry",scope="repository:team/app:push"`)
		}
		return res, nil
	})
	c := Client(base)
	for range 2 {
		res, err := c.Get("https://registry.example/v2/team/app/manifests/latest")
		if err != nil || res.StatusCode != 200 {
			t.Fatal(err)
		}
		res.Body.Close()
	}
	if issued != 1 {
		t.Fatal(issued)
	}
	if _, err := c.Get("https://registry.example/v2/team/other/manifests/latest"); err == nil {
		t.Fatal("accepted foreign issuer")
	}
}

func TestTokenRejectionRenewsOnce(t *testing.T) {
	base := upstream.Client(false, 1)
	issued := 0
	base.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		res := &http.Response{StatusCode: 200, Body: http.NoBody, Header: make(http.Header)}
		if r.URL.Path == "/token" {
			issued++
			res.Body = io.NopCloser(strings.NewReader(`{"token":"short","expires_in":1}`))
		} else {
			res.StatusCode = 401
			res.Header.Set("WWW-Authenticate", `Bearer realm="https://registry.example/token"`)
		}
		return res, nil
	})
	c := Client(base)
	res, err := c.Get("https://registry.example/v2/team/repo/manifests/tag")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if issued != 1 || res.StatusCode != 401 || len(c.Transport.(*transport).tokens) != 0 {
		t.Fatal("unbounded retry or rejected token retained")
	}
}
