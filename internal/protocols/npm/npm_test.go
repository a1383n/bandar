package npm

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/a1383n/bandar/internal/protocols/registry"
)

func TestDigest(t *testing.T) {
	v := base64.StdEncoding.EncodeToString(make([]byte, 64))
	d, err := digest("sha512-" + v)
	if err != nil || d.Value != strings.Repeat("0", 128) {
		t.Fatal(d, err)
	}
	for _, bad := range []string{"sha512-abc", "sha256-" + v, "sha512-", "sha1-invalid", "sha512-" + v + " sha512-" + base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", 64)))} {
		if _, err := digest(bad); err == nil {
			t.Error(bad)
		}
	}
}

func TestInvalidIntegrityCannotBecomeUncheckedArchive(t *testing.T) {
	a := registry.Adapter{Format: Format{}}
	for _, value := range []string{"false", "null", "[]", `""`} {
		doc := []byte(`{"name":"pkg","versions":{"1":{"dist":{"tarball":"pkg.tgz","integrity":` + value + `}}}}`)
		if _, err := a.Render("pkg", doc, "/"); err == nil {
			t.Errorf("accepted integrity %s", value)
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
