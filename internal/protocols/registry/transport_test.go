package registry

import (
	"net/http"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestAnonymousRepresentation(t *testing.T) {
	for _, tc := range []struct {
		host, cookie, control string
		keepCookie            bool
	}{
		{"registry.npmjs.org", "__cf_bm=test", "public", false},
		{"registry.npmjs.org", "session=test", "public", true},
		{"mirror.example.org", "__cf_bm=test", "public", true},
		{"registry.npmjs.org", "__cf_bm=test", "private", true},
	} {
		req, _ := http.NewRequest("GET", "https://"+tc.host+"/package", nil)
		req.Header.Set("Authorization", "test")
		req.Header.Set("Cookie", "test")
		transport := PublicTransport{roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Accept") != "*/*" {
				t.Fatal("request variance")
			}
			return &http.Response{Header: http.Header{"Set-Cookie": {tc.cookie}, "Cache-Control": {tc.control}, "Vary": {"Accept, Origin"}}}, nil
		})}
		res, err := transport.RoundTrip(req)
		if err != nil || res.Header.Get("Vary") != "Origin" || (res.Header.Get("Set-Cookie") != "") != tc.keepCookie {
			t.Fatal(tc)
		}
	}
}

func TestMetadataVariant(t *testing.T) {
	a := Adapter{Format: testNPM{}}
	for _, tc := range []struct{ header, want string }{
		{installAccept, installType}, {installType, installType}, {"application/json", ""}, {"*/*", ""},
		{installType + ";q=0", ""}, {installType + ";q=0.1, application/json", ""}, {installType + ";q=NaN", ""},
	} {
		if got := a.MetadataVariant(tc.header); got != tc.want {
			t.Error(tc, got)
		}
	}
}

type testNPM struct{ Format }

func (testNPM) Name() string { return "npm" }
