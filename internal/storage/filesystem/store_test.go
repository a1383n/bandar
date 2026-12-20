package filesystem

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestPublication(t *testing.T) {
	store, err := New(filepath.Join(t.TempDir(), "data"))
	if err != nil {
		t.Fatal(err)
	}
	if err = store.SetLimits(64, 4096); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err = store.PutSized(ctx, strings.NewReader("short"), nil, 10); err == nil {
		t.Fatal("accepted short input")
	}
	if _, err = store.PutSized(ctx, strings.NewReader(strings.Repeat("a", 65)), nil, -1); err == nil {
		t.Fatal("accepted oversized input")
	}
	if store.Usage() != 0 {
		t.Fatal("failed writes retained space")
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			blob, err := store.PutSized(ctx, strings.NewReader("same"), nil, 4)
			if err != nil {
				t.Error(err)
				return
			}
			f, err := store.Open(ctx, blob.Digest)
			if err != nil {
				t.Error(err)
				return
			}
			defer f.Close()
			data, err := io.ReadAll(f)
			if err != nil || string(data) != "same" {
				t.Errorf("read %q: %v", data, err)
			}
		})
	}
	wg.Wait()
	if store.Usage() != 4 {
		t.Fatalf("used=%d", store.Usage())
	}
}
