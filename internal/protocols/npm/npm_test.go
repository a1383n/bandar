package npm

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/a1383n/bandar/internal/core"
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

func TestArchiveMetadata(t *testing.T) {
	f := Format{}
	for _, bad := range []string{"pkg/-/other-1.tgz", "pkg/-/pkg-1.tgz/extra", "pkg/-/pkg-1.tgz?x", "pkg/-/pkg-.tgz", "pkg/-/pkg-../secret.tgz", "pkg/-/pkg-%2f.tgz", "@scope/-/pkg-1.tgz", "pkg/other/pkg-1.tgz"} {
		if _, ok := f.ArchiveMetadata(bad); ok {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestArchiveAliasRequiresUnambiguousOrigin(t *testing.T) {
	origin, _ := url.Parse("https://registry.example/npm/")
	a := registry.Adapter{Format: Format{}, Origin: origin}
	const path = "pkg/-/pkg-1.tgz"
	for _, raw := range []string{"https://other.invalid/npm/" + path, "https://user@registry.example/npm/" + path, "/npm/" + path + "?token=x", "/" + path, "/npm/" + path + "#x"} {
		doc := []byte(fmt.Sprintf(`{"name":"pkg","versions":{"1":{"dist":{"tarball":%q}}}}`, raw))
		if _, err := a.ArchiveAlias(path, doc); !errors.Is(err, core.ErrNotFound) {
			t.Errorf("URL %s: %v", raw, err)
		}
	}
	doc := []byte(fmt.Sprintf(`{"name":"pkg","versions":{"1":{"dist":{"tarball":"/npm/pkg/-/pkg-1.tgz"}},"2":{"dist":{"tarball":"/npm/pkg/-/pkg-1.tgz","integrity":"sha512-%s"}}}}`, base64.StdEncoding.EncodeToString(make([]byte, 64))))
	if _, err := a.ArchiveAlias(path, doc); !errors.Is(err, registry.Invalid) {
		t.Fatal("ambiguous link", err)
	}
}
