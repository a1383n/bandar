package filesystem

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/a1383n/bandar/internal/core"
	"golang.org/x/sys/unix"
)

// A bounded set of slots serializes verification and publication per digest.
// A collision costs a rehash, never a false hit.
type verificationSlot struct {
	sync.Mutex
	digest string
	stamp  fileStamp
}

type fileStamp struct {
	dev, ino uint64
	size     int64
	changed  unix.Timespec
}

func stamp(f *os.File) (fileStamp, error) {
	var st unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &st); err != nil {
		return fileStamp{}, err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG {
		return fileStamp{}, errors.New("non-regular blob")
	}
	return fileStamp{uint64(st.Dev), uint64(st.Ino), st.Size, st.Ctim}, nil
}

type Store struct {
	verified [4096]verificationSlot
	checks   chan struct{}
	root     string
	limit    int64
	capacity int64
	used     atomic.Int64
}

var _ core.BlobStore = (*Store)(nil)

func New(root string) (*Store, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}

	dirs := []string{root, filepath.Join(root, "blobs"), filepath.Join(root, "blobs", "sha256"), filepath.Join(root, "tmp")}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, err
		}
		info, err := os.Lstat(dir)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() || info.Mode().Perm()&0022 != 0 {
			return nil, fmt.Errorf("unsafe storage directory")
		}
	}

	for _, dir := range []string{filepath.Join(root, "blobs"), root, filepath.Dir(root)} {
		if err := syncDirectory(dir); err != nil {
			return nil, err
		}
	}
	return &Store{root: root, limit: 1 << 30, checks: make(chan struct{}, 4)}, nil
}

func (s *Store) slot(digest core.Digest) *verificationSlot {
	prefix, _ := hex.DecodeString(digest.Value[:4])
	return &s.verified[(int(prefix[0])<<4)|int(prefix[1]>>4)]
}

func (s *Store) blobPath(digest core.Digest) (string, error) {
	if digest.Algorithm != "sha256" {
		return "", fmt.Errorf("unsupported digest algorithm")
	}

	if len(digest.Value) != 64 ||
		digest.Value != strings.ToLower(digest.Value) {
		return "", fmt.Errorf("invalid digest")
	}

	if _, err := hex.DecodeString(digest.Value); err != nil {
		return "", fmt.Errorf("invalid digest: %w", err)
	}

	return filepath.Join(
		s.root,
		"blobs",
		"sha256",
		digest.Value[:2],
		digest.Value,
	), nil
}

func (s *Store) Put(
	ctx context.Context,
	reader io.Reader,
	expected *core.Digest,
) (core.Blob, error) {
	if err := ctx.Err(); err != nil {
		return core.Blob{}, err
	}

	return s.PutSized(ctx, reader, expected, -1)
}

func (s *Store) PutSized(ctx context.Context, reader io.Reader, expected *core.Digest, length int64) (core.Blob, error) {
	if length > s.limit {
		return core.Blob{}, fmt.Errorf("artifact exceeds size limit")
	}
	reserve := length
	if reserve < 0 {
		reserve = s.limit
	}
	if s.capacity > 0 && s.used.Add(reserve) > s.capacity {
		s.used.Add(-reserve)
		return core.Blob{}, fmt.Errorf("blob capacity exhausted")
	}
	retained := int64(0)
	defer func() {
		if s.capacity > 0 {
			s.used.Add(retained - reserve)
		}
	}()
	hasher := sha256.New()
	var verifier hash.Hash
	if expected != nil {
		switch expected.Algorithm {
		case "sha256":
			verifier = hasher
		case "sha512":
			verifier = sha512.New()
		default:
			return core.Blob{}, fmt.Errorf("unsupported expected digest algorithm")
		}
		decoded, e := hex.DecodeString(expected.Value)
		if e != nil || len(decoded) != verifier.Size() || expected.Value != strings.ToLower(expected.Value) {
			return core.Blob{}, fmt.Errorf("invalid expected digest")
		}
	}

	tmp, err := os.CreateTemp(
		filepath.Join(s.root, "tmp"),
		"blob-*",
	)
	if err != nil {
		return core.Blob{}, err
	}

	staged := true
	defer func() {
		if staged {
			os.Remove(tmp.Name())
		}
	}()
	defer tmp.Close()

	writers := []io.Writer{tmp, hasher}
	if verifier != nil && expected.Algorithm != "sha256" {
		writers = append(writers, verifier)
	}
	// Probe one byte beyond the limit without writing it to staging.
	bound := s.limit
	if length >= 0 {
		bound = length
	}
	source := &contextReader{ctx: ctx, reader: reader}
	size, err := io.Copy(io.MultiWriter(writers...), io.LimitReader(source, bound))
	if err == nil && size == bound {
		var probe [1]byte
		n, readErr := io.ReadFull(source, probe[:])
		if n != 0 {
			err = fmt.Errorf("artifact exceeds expected size")
		} else if readErr != io.EOF {
			err = readErr
		}
	}
	if err == nil && length >= 0 && size != length {
		err = io.ErrUnexpectedEOF
	}
	if err != nil {
		return core.Blob{}, err
	}

	digest := core.Digest{
		Algorithm: "sha256",
		Value:     hex.EncodeToString(hasher.Sum(nil)),
	}

	if verifier != nil && hex.EncodeToString(verifier.Sum(nil)) != expected.Value {
		return core.Blob{}, fmt.Errorf("%w: digest mismatch", core.ErrIntegrity)
	}

	if err := ctx.Err(); err != nil {
		return core.Blob{}, err
	}

	destination, err := s.blobPath(digest)
	if err != nil {
		return core.Blob{}, err
	}

	if err := os.MkdirAll(
		filepath.Dir(destination), 0700,
	); err != nil {
		return core.Blob{}, err
	}

	if err := tmp.Sync(); err != nil {
		return core.Blob{}, err
	}

	if err := tmp.Close(); err != nil {
		return core.Blob{}, err
	}

	slot := s.slot(digest)
	slot.Lock()
	defer slot.Unlock()
	// Replace damaged regular files only after fully verifying and syncing staging.
	if err := os.Link(tmp.Name(), destination); err == nil {
		retained = size
		// Unlink staging before releasing the slot. Removing a hard link
		// changes ctime and would invalidate a concurrent reader's stamp.
		if err := os.Remove(tmp.Name()); err != nil {
			return core.Blob{}, err
		}
		staged = false
	} else if !errors.Is(err, os.ErrExist) {
		return core.Blob{}, err
	} else {
		existing, e := s.open(ctx, slot, destination, digest.Value)
		if e == nil {
			if e = existing.Close(); e != nil {
				return core.Blob{}, e
			}
		} else if errors.Is(e, core.ErrIntegrity) {
			info, err := os.Lstat(destination)
			if err != nil {
				return core.Blob{}, err
			}
			if !info.Mode().IsRegular() {
				return core.Blob{}, core.ErrIntegrity
			}
			if err := os.Rename(tmp.Name(), destination); err != nil {
				return core.Blob{}, err
			}
			staged = false
			// A restart may have counted the truncated length. Conservatively
			// reserve growth until the next exclusive sweep reconciles usage.
			retained = max(0, size-info.Size())
		} else {
			return core.Blob{}, e
		}
	}
	for _, directory := range []string{filepath.Dir(destination), filepath.Dir(filepath.Dir(destination))} {
		if err := syncDirectory(directory); err != nil {
			return core.Blob{}, err
		}
	}

	return core.Blob{
		Digest: digest,
		Size:   size,
	}, nil
}

func (s *Store) Open(
	ctx context.Context,
	digest core.Digest,
) (io.ReadCloser, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	path, err := s.blobPath(digest)
	if err != nil {
		return nil, err
	}

	slot := s.slot(digest)
	slot.Lock()
	defer slot.Unlock()
	file, err := s.open(ctx, slot, path, digest.Value)
	if err != nil {
		return nil, err
	}
	return file, nil
}

// The caller holds the slot throughout. Read only regular files and never
// follow a final symlink. A changed inode or change time requires a new hash.
func (s *Store) open(ctx context.Context, slot *verificationSlot, path, value string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return nil, core.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()
		}
	}()
	before, err := stamp(f)
	if err != nil {
		return nil, err
	}
	if slot.digest != value || slot.stamp != before {
		select {
		case s.checks <- struct{}{}:
			defer func() { <-s.checks }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		h := sha256.New()
		if _, err := io.Copy(h, &contextReader{ctx: ctx, reader: io.NewSectionReader(f, 0, before.size)}); err != nil {
			return nil, err
		}
		after, err := stamp(f)
		if err != nil {
			return nil, err
		}
		if before != after || hex.EncodeToString(h.Sum(nil)) != value {
			return nil, core.ErrIntegrity
		}
		slot.digest, slot.stamp = value, before
	}
	ok = true
	return f, nil
}

func (s *Store) Delete(
	ctx context.Context,
	digest core.Digest,
) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	path, err := s.blobPath(digest)
	if err != nil {
		return err
	}

	slot := s.slot(digest)
	slot.Lock()
	defer slot.Unlock()
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("non-regular blob")
	}
	err = os.Remove(path)
	if err == nil && s.capacity > 0 {
		s.used.Add(-info.Size())
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	return err
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r *contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}

	return r.reader.Read(p)
}

// SetLimits initializes accounting before the store is exposed to callers.
// The caller must own exclusive access to the data directory.
func (s *Store) SetLimits(artifact, capacity int64) error {
	var bytes int64
	err := filepath.WalkDir(filepath.Join(s.root, "blobs"), func(_ string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unexpected non-regular blob")
		}
		bytes += info.Size()
		return nil
	})
	if err == nil {
		s.limit, s.capacity = artifact, capacity
		s.used.Store(bytes)
	}
	return err
}

func (s *Store) Usage() int64 { return s.used.Load() }

// CleanStaging removes files left by interrupted writes while the store is offline.
func (s *Store) CleanStaging() error {
	path := filepath.Join(s.root, "tmp")
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "blob-") || !entry.Type().IsRegular() {
			return fmt.Errorf("unexpected staging directory entry")
		}
		if err := os.Remove(filepath.Join(path, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

// SweepOrphans requires exclusive offline ownership and no active readers.
func (s *Store) SweepOrphans(referenced func(string) (bool, error)) (int, error) {
	root := filepath.Join(s.root, "blobs", "sha256")
	removed := 0
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		expected, err := s.blobPath(core.Digest{Algorithm: "sha256", Value: entry.Name()})
		if err != nil || expected != path || !entry.Type().IsRegular() {
			return fmt.Errorf("unexpected blob entry")
		}
		live, err := referenced(entry.Name())
		if err != nil || live {
			return err
		}
		if err = os.Remove(path); err != nil {
			return err
		}
		removed++
		return nil
	})
	return removed, err
}

func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}
