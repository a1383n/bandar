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
	npm := strings.Replace(base, "type: apt", "type: npm", 1)
	alpine := strings.Replace(base, "type: apt", "type: alpine", 1)
	docker := "  - name: hub\n    type: docker\n    upstream: https://registry-1.docker.io\n"
	for _, tc := range []struct {
		name, body string
		valid      bool
	}{
		{"valid", base, true},
		{"offline", "offline_only: true\noffline_grace: 0s\n" + base, true},
		{"negative grace", "offline_grace: -1s\n" + base, false},
		{"too long grace", "offline_grace: 8761h\n" + base, false},
		{"no queue", "queue_size: 0\n" + base, true},
		{"queue negative", "queue_size: -1\n" + base, false},
		{"queue large", "queue_size: 4097\n" + base, false},
		{"no timeout", "queue_timeout: 0s\n" + base, false},
		{"long timeout", "queue_timeout: 61s\n" + base, false},
		{"repository limit", base + "    downloads: 24\n", true},
		{"invalid repository limit", base + "    downloads: 129\n", false},
		{"adaptive npm", npm + "    metadata_max_ttl: 1h\n", true},
		{"short adaptive", npm + "    metadata_max_ttl: 1m\n", false},
		{"long adaptive", npm + "    metadata_max_ttl: 25h\n", false},
		{"adaptive apt", base + "    metadata_max_ttl: 1h\n", false},
		{"npm metadata", npm + "    max_metadata_bytes: 134217728\n", true},
		{"npm oversized", npm + "    max_metadata_bytes: 134217729\n", false},
		{"npm negative", npm + "    max_metadata_bytes: -1\n", false},
		{"apt metadata", base + "    max_metadata_bytes: 100\n", false},
		{"alpine", alpine, true},
		{"alpine host", alpine + "    host: example.org\n", true},
		{"alpine public URL", alpine + "    public_url: https://example.org\n", false},
		{"alpine keyring", alpine + "    keyring: keys\n", false},
		{"alpine expiry", alpine + "    require_valid_until: true\n", false},
		{"alpine stale", alpine + "    stale_if_error: 1h\n", false},
		{"alpine public HTTP", strings.Replace(alpine, "https:", "http:", 1), false},
		{"npm", strings.Replace(base, "type: apt", "type: npm", 1) + "    public_url: https://example.org/npm/\n", true},
		{"composer", strings.Replace(base, "type: apt", "type: composer", 1) + "    host: composer.example.org\n", true},
		{"bad public url", strings.Replace(base, "type: apt", "type: npm", 1) + "    public_url: https://user@example.org/\n", false},
		{"host collision", strings.Replace(base, "type: apt", "type: composer", 1) + "    host: shared.example.org\n" + docker + "    host: shared.example.org\n", false},
		{"apt public url", base + "    public_url: https://example.org/\n", false},
		{"port overflow", strings.Replace(base, ".invalid/", ".invalid:65536/", 1), false},
		{"port zero", strings.Replace(base, ".invalid/", ".invalid:0/", 1), false},
		{"mixed", base + docker, true},
		{"multiple hosts", base + docker + "    host: one.example\n" + strings.Replace(docker, "name: hub", "name: second", 1) + "    host: two.example\n", true},
		{"duplicate hosts", base + docker + "    host: one.example\n" + strings.Replace(docker, "name: hub", "name: second", 1) + "    host: ONE.example\n", false},
		{"stale bound", base + "    stale_if_error: 25h\n", false},
		{"prefetch missing interval", base + "    prefetch: [pool/a]\n", false},
		{"duplicate registry", base + docker + strings.Replace(docker, "name: hub", "name: second", 1), false},
		{"docker path", base + docker + "    path: /docker\n", false},
		{"docker keyring", base + docker + "    keyring: file\n", false},
		{"docker prefix", base + strings.Replace(docker, ".io", ".io/path", 1), false},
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
			if tc.name == "npm metadata" && cfg.Repositories[0].MaxMetadataBytes != 128<<20 {
				t.Fatal("metadata override ignored")
			}
			if tc.name == "offline" && (!cfg.OfflineOnly || cfg.OfflineGrace != 0) {
				t.Fatal("offline settings ignored")
			}
			if tc.name == "valid" && (cfg.OfflineGrace != 720*time.Hour || cfg.OfflineOnly || cfg.Downloads != 32 || cfg.QueueSize != 256 || cfg.QueueTimeout != 10*time.Second) {
				t.Fatal("unexpected admission defaults")
			}
			if tc.valid && (cfg.Listen != "127.0.0.1:8081" || cfg.Data != "cache" || cfg.Repositories[0].MetadataTTL != 2*time.Minute) {
				t.Fatalf("unexpected config %+v", cfg)
			}
		})
	}
}

func TestProxyConfig(t *testing.T) {
	for _, address := range []string{"http://localhost:3128", "https://localhost", "socks5://localhost:1080", "socks5h://localhost"} {
		config := Proxy{URL: address, ExcludeDomains: []string{" .Example.org. ", "*.other.example"}}
		if err := config.validate(); err != nil {
			t.Fatal(err)
		}
		if config.ExcludeDomains[0] != "example.org" || config.ExcludeDomains[1] != "other.example" {
			t.Fatalf("invalid normalized domains: %v", config.ExcludeDomains)
		}
	}
	for _, proxy := range []Proxy{
		{URL: "ftp://user:secret@localhost"},
		{URL: "http://localhost:99999"},
		{URL: "http://localhost/path"},
		{ExcludeDomains: []string{"example.org:80"}},
		{ExcludeDomains: []string{"*"}},
	} {
		if err := proxy.validate(); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatalf("unexpected validation result %v", err)
		}
	}
}

func TestLoggingOverrides(t *testing.T) {
	file := filepath.Join(t.TempDir(), "bandar.yaml")
	content := "logging:\n  format: json\n  level: info\nrepositories:\n  - name: test\n    type: apt\n    upstream: https://example.invalid\n"
	if err := os.WriteFile(file, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("BANDAR_LOG_FORMAT", "text")
	t.Setenv("BANDAR_LOG_LEVEL", "WARN")
	cfg, err := Load(file)
	if err != nil || cfg.Logging != (Logging{Format: "text", Level: "warn", Access: true}) {
		t.Fatalf("logging %+v: %v", cfg.Logging, err)
	}
	disabled := strings.Replace(content, "logging:", "logging:\n  access: false", 1)
	if err := os.WriteFile(file, []byte(disabled), 0600); err != nil {
		t.Fatal(err)
	}
	if cfg, err := Load(file); err != nil || cfg.Logging.Access {
		t.Fatalf("explicit access opt-out: %v", err)
	}
	t.Setenv("BANDAR_LOG_LEVEL", "unknown")
	if _, err = Load(file); err == nil {
		t.Fatal("invalid logging level accepted")
	}
}

func TestRepositoryRoutes(t *testing.T) {
	for _, tc := range []struct {
		a, b  string
		valid bool
	}{
		{"host: mirror.example, path: /alpine", "host: MIRROR.example, path: /docker/ubuntu", true},
		{"path: /a", "path: /ab", true},
		{"host: a.example, path: /linux", "host: b.example, path: /linux", true},
		{"host: a.example, path: /", "host: b.example, path: /linux", true},
		{"host: a.example, path: /linux", "host: A.example, path: /linux/", false},
		{"path: /linux", "host: a.example, path: /linux/apt", false},
		{"path: /", "path: /apt", false},
		{"host: bad:80", "path: /apt", false},
		{"path: /admin/x", "path: /apt", false},
		{"path: /v2", "path: /apt", false},
		{"path: /repositories/test", "path: /apt", false},
		{"path: /metrics", "path: /apt", false},
		{"path: //", "path: /apt", false},
		{"path: /x/../y", "path: /apt", false},
		{"path: /x%2fy", "path: /apt", false},
		{"path: relative", "path: /apt", false},
	} {
		file := filepath.Join(t.TempDir(), "routes.yaml")
		body := "repositories:\n  - {name: one, type: alpine, upstream: https://one.example, " + tc.a + "}\n  - {name: two, type: apt, upstream: https://two.example, " + tc.b + "}\n"
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(file); (err == nil) != tc.valid {
			t.Errorf("%s + %s: %v", tc.a, tc.b, err)
		}
	}
}
