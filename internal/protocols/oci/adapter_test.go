package oci

import (
	"strings"
	"testing"
)

func TestManifestDescriptors(t *testing.T) {
	d := `{"digest":"sha256:` + strings.Repeat("a", 64) + `","size":42}`
	image := `{"schemaVersion":2,"config":` + d + `,"layers":[` + d + `]}`
	for body, valid := range map[string]bool{
		image: true,
		`{"schemaVersion":2,"manifests":[` + d + `]}`: true,
		strings.ReplaceAll(image, "42", "-1"):         false,
		strings.ReplaceAll(image, "sha256:", "bad:"):  false,
		`{"schemaVersion":2,"layers":[]}`:             false,
		`{"schemaVersion":2,"manifests":[{}]}`:        false,
	} {
		if _, err := (Adapter{}).ValidateMetadata(t.Context(), "", []byte(body), nil); (err == nil) != valid {
			t.Errorf("valid=%v for %s", valid, body)
		}
	}
}
