package apt

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/a1383n/bandar/internal/core"
)

func TestVerifiedReleaseAndIndexes(t *testing.T) {
	if _, err := exec.LookPath("gpgv"); err != nil {
		t.Skip("gpgv unavailable")
	}
	fixture := "../../../tests/fixtures/apt"
	a := Adapter{MetadataTTL: time.Minute}
	if _, err := a.Keyring(filepath.Join(fixture, "archive.gpg")); err != nil {
		t.Fatal(err)
	}
	peer := func(path string) ([]byte, error) { return os.ReadFile(filepath.Join(fixture, "repo", path)) }
	ctx := context.Background()
	for _, name := range []string{"InRelease", "Release", "Release.gpg"} {
		path := "dists/stable/" + name
		body, err := peer(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = a.ValidateMetadata(ctx, path, body, peer); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		body[len(body)/2] ^= 1
		if _, err = a.ValidateMetadata(ctx, path, body, peer); err == nil {
			t.Errorf("accepted damaged %s", name)
		}
	}
	expectation, err := a.IndexIntegrity(ctx, "dists/stable/main/binary-amd64/Packages.gz", peer)
	if err != nil || expectation.Digest.Algorithm != "sha256" || expectation.Size == 0 || expectation.Generation == "" {
		t.Fatalf("invalid expectation %+v: %v", expectation, err)
	}
	if _, err = a.IndexIntegrity(ctx, "dists/stable/main/binary-amd64/Sources.gz", peer); err == nil {
		t.Error("accepted index absent from Release")
	}
}

func TestExpiryAndByHash(t *testing.T) {
	a := Adapter{RequireValidUntil: true}
	t1, err := a.ValidateMetadata(context.Background(), "dists/stable/Release", []byte("Valid-Until: Wed, 01 Jan 2020 00:00:00 UTC\n"), nil)
	if err != nil || t1.Year() != 2020 {
		t.Fatalf("expiry %v: %v", t1, err)
	}
	if _, err = a.ValidateMetadata(context.Background(), "dists/stable/Release", []byte("Origin: local\n"), nil); err == nil {
		t.Error("expected missing expiry error")
	}
	for _, algorithm := range []string{"SHA256", "SHA512"} {
		length := 64
		if algorithm == "SHA512" {
			length = 128
		}
		policy := a.Policy(core.CacheKey{Path: "dists/stable/main/by-hash/" + algorithm + "/" + strings.Repeat("a", length)})
		if policy.Mode != core.CacheImmutable || policy.ExpectedDigest.Algorithm != strings.ToLower(algorithm) {
			t.Errorf("invalid by-hash policy %+v", policy)
		}
	}
}

func TestZeroExpiryIsNotMissing(t *testing.T) {
	if _, err := (Adapter{}).expiry([]byte("Valid-Until: Mon, 01 Jan 0001 00:00:00 +0000\n")); err == nil {
		t.Fatal("zero date confused with missing expiry")
	}
}
