package filesystem

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestCapacityAndDelete(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SetLimits(4, 4); err != nil {
		t.Fatal(err)
	}
	put := func() error {
		_, err := s.PutSized(t.Context(), strings.NewReader("full"), nil, 4)
		return err
	}
	b, err := s.PutSized(t.Context(), strings.NewReader("once"), nil, 4)
	if err != nil {
		t.Fatal(err)
	}
	if put() == nil || s.Usage() != 4 {
		t.Fatal("capacity not enforced")
	}
	for range 2 {
		if err = s.Delete(t.Context(), b.Digest); err != nil {
			t.Fatal(err)
		}
	}
	if s.Usage() != 0 || put() != nil {
		t.Fatal("reservation was not recovered")
	}
}

func TestFullFilesystem(t *testing.T) {
	if os.Getenv("BANDAR_TEST_ENOSPC") != "1" {
		t.Skip("requires an isolated 4 MiB tmpfs")
	}
	dir := t.TempDir()
	var stat syscall.Statfs_t
	if err := syscall.Statfs(dir, &stat); err != nil || stat.Type != 0x01021994 || stat.Blocks*uint64(stat.Bsize) > 4<<20 {
		t.Fatal("requires isolated tmpfs of at most 4 MiB")
	}
	s, err := New(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SetLimits(8<<20, 16<<20); err != nil {
		t.Fatal(err)
	}
	_, err = s.PutSized(t.Context(), io.LimitReader(zeroReader{}, 8<<20), nil, 8<<20)
	if !errors.Is(err, syscall.ENOSPC) || s.Usage() != 0 {
		t.Fatalf("err=%v used=%d", err, s.Usage())
	}
	entries, err := os.ReadDir(filepath.Join(dir, "data", "tmp"))
	if err != nil || len(entries) != 0 {
		t.Fatal("abandoned staging", err)
	}
	if _, err = s.PutSized(t.Context(), strings.NewReader("retry"), nil, 5); err != nil {
		t.Fatal(err)
	}
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) { clear(p); return len(p), nil }
