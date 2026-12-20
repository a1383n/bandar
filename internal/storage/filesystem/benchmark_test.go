package filesystem

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"testing"
)

func BenchmarkStreamPublication(b *testing.B) {
	store, err := New(filepath.Join(b.TempDir(), "data"))
	if err != nil {
		b.Fatal(err)
	}
	// Each iteration changes the content to measure publication rather than reuse.
	for _, size := range []int{1 << 20, 16 << 20} {
		b.Run(fmt.Sprintf("%dMiB", size>>20), func(b *testing.B) {
			payload := make([]byte, size)
			b.SetBytes(int64(size))
			b.ReportAllocs()
			b.ResetTimer()
			for n := range b.N {
				payload[0], payload[1], payload[2], payload[3] = byte(n), byte(n>>8), byte(n>>16), byte(n>>24)
				blob, err := store.PutSized(context.Background(), bytes.NewReader(payload), nil, int64(size))
				if err != nil {
					b.Fatal(err)
				}
				b.StopTimer()
				if err = store.Delete(context.Background(), blob.Digest); err != nil {
					b.Fatal(err)
				}
				b.StartTimer()
			}
		})
	}
}

func BenchmarkSHA256(b *testing.B) {
	payload := make([]byte, 1<<20)
	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	for range b.N {
		_ = sha256.Sum256(payload)
	}
}
