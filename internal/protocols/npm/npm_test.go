package npm

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestDigest(t *testing.T) {
	v := base64.StdEncoding.EncodeToString(make([]byte, 64))
	d, err := digest("sha512-" + v)
	if err != nil || d.Value != strings.Repeat("0", 128) {
		t.Fatal(d, err)
	}
	for _, bad := range []string{"sha512-abc", "sha256-" + v, "sha512-"} {
		if _, err := digest(bad); err == nil {
			t.Error(bad)
		}
	}
}

func TestNames(t *testing.T) {
	f := Format{}
	for _, name := range []string{"../name", "@scope/../x", "-/v1/search", "@scope%2fpkg", "pkg/file"} {
		if f.Metadata(name) {
			t.Error(name)
		}
	}
}
