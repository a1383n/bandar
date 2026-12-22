package alpine

import (
	"testing"
	"time"

	"github.com/a1383n/bandar/internal/core"
)

func TestPolicy(t *testing.T) {
	a := Adapter{MetadataTTL: 3 * time.Minute}
	for _, tc := range []struct {
		path string
		ttl  time.Duration
	}{
		{"v3.23/main/x86_64/APKINDEX.tar.gz", a.MetadataTTL},
		{"edge/testing/aarch64/Packages.adb", a.MetadataTTL},
		{"community/armv7/libstdc++-14.2.0-r1.apk", 24 * time.Hour},
		{"x86_64/busybox-1.37.0-r5.apk", 24 * time.Hour},
		{"x86_64/APKINDEX.tar.gz.asc", 0}, {"bad//file.apk", 0}, {"../file.apk", 0}, {"a/%2ffile.apk", 0}, {"a/b.apk?x", 0}, {"file.apk", 0}, {"a/latest.iso", 0},
	} {
		policy := a.Policy(core.CacheKey{Path: tc.path})
		mode := core.CacheRevalidate
		if tc.ttl == 0 {
			mode = core.CacheReject
		}
		if policy.Mode != mode || policy.TTL != tc.ttl || a.Metadata(tc.path) {
			t.Errorf("%s: %+v", tc.path, policy)
		}
	}
}

func FuzzPolicy(f *testing.F) {
	f.Add("v3.23/community/aarch64/APKINDEX.tar.gz")
	f.Add("edge/testing/x86_64/pkg-1-r0.apk")
	f.Fuzz(func(t *testing.T, path string) {
		a := Adapter{MetadataTTL: time.Minute}
		p := a.Policy(core.CacheKey{Path: path})
		if p.Mode != core.CacheReject && p.Mode != core.CacheRevalidate {
			t.Fatal(p)
		}
		if a.Policy(core.CacheKey{Path: path, Query: "x=1"}).Mode != core.CacheReject {
			t.Fatal("query accepted")
		}
	})
}
