package apt

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/a1383n/bandar/internal/core"
)

type Adapter struct {
	MetadataTTL       time.Duration
	RequireValidUntil bool
	keyring           []byte
	verifier          string
}

func (Adapter) Name() string { return "apt" }

func (a Adapter) Policy(key core.CacheKey) core.CachePolicy {
	parts := strings.Split(key.Path, "/")
	if len(parts) < 2 {
		return core.CachePolicy{}
	}
	if len(parts) > 3 && parts[0] == "dists" && parts[len(parts)-3] == "by-hash" {
		algorithm := strings.ToLower(parts[len(parts)-2])
		digest := parts[len(parts)-1]
		size := map[string]int{"sha256": 64, "sha512": 128}[algorithm]
		if size != 0 && len(digest) == size && digest == strings.ToLower(digest) {
			if _, err := hex.DecodeString(digest); err == nil {
				return core.CachePolicy{Mode: core.CacheImmutable, TTL: 365 * 24 * time.Hour, ExpectedDigest: core.Digest{Algorithm: algorithm, Value: digest}}
			}
		}
		return core.CachePolicy{Mode: core.CacheReject}
	}
	if parts[0] == "pool" {
		return core.CachePolicy{Artifact: true, Mode: core.CacheRevalidate, TTL: 24 * time.Hour}
	}
	if parts[0] == "dists" {
		return core.CachePolicy{Mode: core.CacheRevalidate, TTL: a.MetadataTTL}
	}
	return core.CachePolicy{}
}

// Keyring binds verification to operator-provided binary public keys.
// Its fingerprint separates previously cached entries after a trust change.
func (a *Adapter) Keyring(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, (2<<20)+1))
	if err != nil || len(raw) > 2<<20 {
		return "", errors.New("cannot read bounded archive keyring")
	}
	if len(raw) == 0 || bytes.HasPrefix(raw, []byte("-----BEGIN")) {
		return "", errors.New("keyring must be a binary OpenPGP keyring")
	}
	a.verifier, err = exec.LookPath("gpgv")
	if err != nil {
		return "", errors.New("gpgv is required for server verification")
	}
	a.keyring = raw
	return fmt.Sprintf("%x", sha256.Sum256(raw)), nil
}

func (Adapter) Metadata(path string) bool {
	if !strings.HasPrefix(path, "dists/") {
		return false
	}
	switch path[strings.LastIndex(path, "/")+1:] {
	case "InRelease", "Release", "Release.gpg":
		return true
	default:
		return false
	}
}

// ValidateMetadata preserves the original response bytes and returns a signed
// freshness cap. In transparent mode the cap alone grants no archive trust.
func (a Adapter) ValidateMetadata(ctx context.Context, path string, body []byte, peer func(string) ([]byte, error)) (time.Time, error) {
	release, err := a.releaseBody(ctx, path, body, peer)
	if err != nil {
		return time.Time{}, err
	}
	if release == nil {
		return time.Time{}, nil
	}
	return a.expiry(release)
}

func (a Adapter) releaseBody(ctx context.Context, path string, body []byte, peer func(string) ([]byte, error)) ([]byte, error) {
	if strings.HasSuffix(path, "/InRelease") {
		if !bytes.HasPrefix(body, []byte("-----BEGIN PGP SIGNED MESSAGE-----")) {
			return nil, errors.New("invalid clearsigned envelope")
		}
		if len(a.keyring) != 0 {
			return a.verify(ctx, body, nil)
		}
		body = bytes.ReplaceAll(body, []byte("\r\n"), []byte("\n"))
		_, body, _ = bytes.Cut(body, []byte("\n\n"))
		var found bool
		body, _, found = bytes.Cut(body, []byte("\n-----BEGIN PGP SIGNATURE-----"))
		if !found {
			return nil, errors.New("missing signature section")
		}
	} else if strings.HasSuffix(path, "/Release.gpg") {
		if len(a.keyring) == 0 {
			return nil, nil
		}
		release, err := peer(strings.TrimSuffix(path, ".gpg"))
		if err != nil {
			return nil, err
		}
		if _, err = a.verify(ctx, release, body); err != nil {
			return nil, err
		}
		body = release
	} else if len(a.keyring) != 0 {
		signature, err := peer(path + ".gpg")
		if err != nil {
			return nil, err
		}
		if _, err = a.verify(ctx, body, signature); err != nil {
			return nil, err
		}
	}
	return body, nil
}

func (a Adapter) expiry(body []byte) (time.Time, error) {
	scanner := bufio.NewScanner(bytes.NewReader(body))
	var expiry, date time.Time
	for scanner.Scan() {
		name, value, ok := strings.Cut(scanner.Text(), ":")
		if !ok {
			continue
		}
		var field *time.Time
		switch strings.ToLower(name) {
		case "valid-until":
			field = &expiry
		case "date":
			field = &date
		default:
			continue
		}
		if !field.IsZero() {
			return time.Time{}, fmt.Errorf("duplicate Release %s", name)
		}
		value = strings.TrimSpace(value)
		parsed, err := time.Parse(time.RFC1123Z, value)
		if err != nil && (strings.HasSuffix(value, " UTC") || strings.HasSuffix(value, " GMT")) {
			parsed, err = time.Parse(time.RFC1123, value)
		}
		if err != nil || parsed.IsZero() {
			return time.Time{}, fmt.Errorf("invalid Release %s", name)
		}
		*field = parsed
	}
	if !date.IsZero() && date.After(time.Now().Add(10*time.Second)) {
		return time.Time{}, errors.New("Release date is in the future")
	}
	if !expiry.IsZero() && !date.IsZero() && expiry.Before(date) {
		return time.Time{}, errors.New("Release expires before its date")
	}

	if err := scanner.Err(); err != nil {
		return time.Time{}, err
	}
	if expiry.IsZero() && a.RequireValidUntil {
		return time.Time{}, errors.New("Valid-Until missing")
	}
	return expiry, nil
}

func (a Adapter) verify(ctx context.Context, body, signature []byte) ([]byte, error) {
	dir, err := os.MkdirTemp("", "bandar-openpgp-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	keyring := filepath.Join(dir, "archive.gpg")
	input := filepath.Join(dir, "release")
	if err = os.WriteFile(keyring, a.keyring, 0600); err != nil {
		return nil, err
	}
	if err = os.WriteFile(input, body, 0600); err != nil {
		return nil, err
	}
	args := []string{"--homedir", dir, "--keyring", keyring}
	var output boundedPlaintext
	if signature == nil {
		args = append(args, "--output", "-")
	}
	args = append(args, "--")
	if signature != nil {
		sig := filepath.Join(dir, "signature")
		if err = os.WriteFile(sig, signature, 0600); err != nil {
			return nil, err
		}
		args = append(args, sig)
	}
	args = append(args, input)
	command := exec.CommandContext(ctx, a.verifier, args...)
	if signature == nil {
		command.Stdout = &output
	}
	if err = command.Run(); err != nil {
		return nil, errors.New("archive signature verification failed")
	}
	if signature == nil {
		return output.Bytes(), nil
	}
	return body, nil
}

// IndexIntegrity consults the authenticated suite Release for canonical indexes.
func (a Adapter) IndexIntegrity(ctx context.Context, path string, peer func(string) ([]byte, error)) (core.Integrity, error) {
	var result core.Integrity
	parts := strings.SplitN(path, "/", 3)
	if len(a.keyring) == 0 || len(parts) != 3 || parts[0] != "dists" || a.Metadata(path) || strings.Contains(path, "/by-hash/") {
		return result, nil
	}
	filename := parts[2][strings.LastIndex(parts[2], "/")+1:]
	required := false
	for _, prefix := range []string{"Packages", "Sources", "Translation-", "Contents-", "Components-", "icons-"} {
		if filename == prefix || strings.HasPrefix(filename, prefix+".") || strings.HasSuffix(prefix, "-") && strings.HasPrefix(filename, prefix) {
			required = true
			break
		}
	}
	if !required {
		return result, nil
	}
	base := "dists/" + parts[1] + "/"
	releasePath := base + "InRelease"
	raw, err := peer(releasePath)
	if errors.Is(err, core.ErrNotFound) {
		releasePath = base + "Release"
		raw, err = peer(releasePath)
	}
	if err != nil {
		return result, err
	}
	body, err := a.releaseBody(ctx, releasePath, raw, peer)
	if err != nil {
		return result, err
	}
	expiry, err := a.expiry(body)
	if err != nil {
		return result, err
	}
	if !expiry.IsZero() && !time.Now().Before(expiry) {
		return result, errors.New("index Release expired")
	}
	return indexCommitment(body, parts[2], expiry)
}

func indexCommitment(body []byte, path string, expiry time.Time) (core.Integrity, error) {
	var result core.Integrity
	scanner := bufio.NewScanner(bytes.NewReader(body))
	var algorithm string
	seen := make(map[string]bool, 2)
	generation := fmt.Sprintf("%x", sha256.Sum256(body))
	for scanner.Scan() {
		line := scanner.Text()
		switch line {
		case "SHA256:":
			algorithm = "sha256"
			continue
		case "SHA512:":
			algorithm = "sha512"
			continue
		}
		if line == "" || line[0] != ' ' && line[0] != '	' {
			algorithm = ""
			continue
		}
		if algorithm == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[2] != path {
			continue
		}
		if seen[algorithm] {
			return result, errors.New("duplicate signed index commitment")
		}
		seen[algorithm] = true
		length := map[string]int{"sha256": 64, "sha512": 128}[algorithm]
		if len(fields[0]) != length {
			return result, errors.New("invalid signed index digest length")
		}
		if _, err := hex.DecodeString(fields[0]); err != nil {
			return result, errors.New("invalid signed index digest")
		}
		size, e := strconv.ParseInt(fields[1], 10, 64)
		if e != nil || size < 0 || result.Digest.Algorithm != "" && result.Size != size {
			return result, errors.New("invalid signed index size")
		}
		if result.Digest.Algorithm == "sha512" {
			continue
		}
		result = core.Integrity{Digest: core.Digest{Algorithm: algorithm, Value: strings.ToLower(fields[0])}, Size: size, Expires: expiry, Generation: generation}
	}
	if err := scanner.Err(); err != nil {
		return result, err
	}
	if result.Digest.Algorithm == "" {
		return result, errors.New("index absent from signed Release")
	}
	return result, nil
}

type boundedPlaintext struct{ bytes.Buffer }

func (w *boundedPlaintext) Write(p []byte) (int, error) {
	if len(p) > (2<<20)-w.Len() {
		return 0, errors.New("verified Release exceeds size limit")
	}
	return w.Buffer.Write(p)
}
