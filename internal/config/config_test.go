package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	base := "repositories:\n  - name: test\n    type: apt\n    upstream: https://example.invalid/debian\n    metadata_ttl: 2m\n"
	t.Setenv("BANDAR_LISTEN", "127.0.0.1:8081")
	t.Setenv("BANDAR_DATA", "cache")
	for _, tc := range []struct {
		name, body string
		valid      bool
	}{
		{"valid", base, true},
		{"unknown", base + "surprise: true\n", false},
		{"documents", base + "---\ndata: cache\n", false},
		{"duplicate", base + "  - name: test\n    type: apt\n    upstream: https://example.invalid\n", false},
		{"origin credentials", strings.Replace(base, "example.invalid", "secret@example.invalid", 1), false},
		{"scheme", strings.Replace(base, "https:", "file:", 1), false},
		{"duration", strings.Replace(base, "2m", "-1m", 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "bandar.yaml")
			if err := os.WriteFile(file, []byte(tc.body), 0600); err != nil {
				t.Fatal(err)
			}
			cfg, err := Load(file)
			if (err == nil) != tc.valid {
				t.Fatalf("Load returned %v", err)
			}
			if tc.valid && (cfg.Listen != "127.0.0.1:8081" || cfg.Data != "cache" || cfg.Repositories[0].MetadataTTL != 2*time.Minute) {
				t.Fatalf("unexpected config %+v", cfg)
			}
		})
	}
}
