package config

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

type Repository struct {
	MetadataMaxTTL    time.Duration `yaml:"metadata_max_ttl"`
	MaxMetadataBytes  int64         `yaml:"max_metadata_bytes"`
	Downloads         int           `yaml:"downloads"`
	Path              string        `yaml:"path"`
	PublicURL         string        `yaml:"public_url"`
	Host              string        `yaml:"host"`
	StaleIfError      time.Duration `yaml:"stale_if_error"`
	Prefetch          []string      `yaml:"prefetch"`
	RefreshInterval   time.Duration `yaml:"refresh_interval"`
	Keyring           string        `yaml:"keyring"`
	RequireValidUntil bool          `yaml:"require_valid_until"`
	Name              string        `yaml:"name"`
	Type              string        `yaml:"type"`
	Upstream          string        `yaml:"upstream"`
	MetadataTTL       time.Duration `yaml:"metadata_ttl"`
	AllowPrivate      bool          `yaml:"allow_private"`
}

type Proxy struct {
	URL            string   `yaml:"url"`
	ExcludeDomains []string `yaml:"exclude_domains"`
}

type Logging struct {
	Access bool   `yaml:"access"`
	Format string `yaml:"format"`
	Level  string `yaml:"level"`
}

type Config struct {
	OfflineOnly      bool          `yaml:"offline_only"`
	OfflineGrace     time.Duration `yaml:"offline_grace"`
	QueueSize        int           `yaml:"queue_size"`
	QueueTimeout     time.Duration `yaml:"queue_timeout"`
	Logging          Logging       `yaml:"logging"`
	Proxy            Proxy         `yaml:"proxy"`
	NegativeTTL      time.Duration `yaml:"negative_ttl"`
	GCInterval       time.Duration `yaml:"gc_interval"`
	Retention        time.Duration `yaml:"retention"`
	Listen           string        `yaml:"listen"`
	Data             string        `yaml:"data"`
	MaxArtifactBytes int64         `yaml:"max_artifact_bytes"`
	MaxStorageBytes  int64         `yaml:"max_storage_bytes"`
	Downloads        int           `yaml:"downloads"`
	TransferTimeout  time.Duration `yaml:"transfer_timeout"`
	Repositories     []Repository  `yaml:"repositories"`
}

var repoName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

func Load(path string) (Config, error) {
	c := Config{OfflineGrace: 30 * 24 * time.Hour, Logging: Logging{Format: "json", Level: "info", Access: true}, Listen: "127.0.0.1:8080", Data: "./data", MaxArtifactBytes: 1 << 30, MaxStorageBytes: 20 << 30, Downloads: 32, QueueSize: 256, QueueTimeout: 10 * time.Second, NegativeTTL: 30 * time.Second, TransferTimeout: 5 * time.Minute, GCInterval: time.Hour, Retention: 30 * 24 * time.Hour}
	f, err := os.Open(path)
	if err != nil {
		return c, err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return c, err
	}
	if !stat.Mode().IsRegular() || stat.Size() > 1<<20 {
		return c, errors.New("configuration must be a regular file up to 1 MiB")
	}
	d := yaml.NewDecoder(io.LimitReader(f, 1<<20))
	d.KnownFields(true)
	if err = d.Decode(&c); err != nil {
		return c, errors.New("invalid YAML configuration or unknown field")
	}
	if err = d.Decode(new(any)); err != io.EOF {
		return c, errors.New("expected one YAML document")
	}
	if value, ok := os.LookupEnv("BANDAR_LISTEN"); ok {
		c.Listen = value
	}
	if value, ok := os.LookupEnv("BANDAR_DATA"); ok {
		c.Data = value
	}
	if value, ok := os.LookupEnv("BANDAR_PROXY_URL"); ok {
		c.Proxy.URL = value
	}
	if value, ok := os.LookupEnv("BANDAR_PROXY_EXCLUDE_DOMAINS"); ok {
		c.Proxy.ExcludeDomains = nil
		if strings.TrimSpace(value) != "" {
			c.Proxy.ExcludeDomains = strings.Split(value, ",")
		}
	}
	if value, ok := os.LookupEnv("BANDAR_LOG_FORMAT"); ok {
		c.Logging.Format = value
	}
	if value, ok := os.LookupEnv("BANDAR_LOG_LEVEL"); ok {
		c.Logging.Level = value
	}
	c.Logging.Format = strings.ToLower(strings.TrimSpace(c.Logging.Format))
	c.Logging.Level = strings.ToLower(strings.TrimSpace(c.Logging.Level))
	switch c.Logging.Format {
	case "json", "text":
	default:
		return c, errors.New("logging format must be json or text")
	}
	switch c.Logging.Level {
	case "debug", "info", "warn", "error":
	default:
		return c, errors.New("logging level must be debug, info, warn or error")
	}
	if err := c.Proxy.validate(); err != nil {
		return c, err
	}
	if c.QueueSize < 0 || c.QueueSize > 4096 || c.QueueTimeout <= 0 || c.QueueTimeout > time.Minute {
		return c, errors.New("invalid download queue limits")
	}
	if strings.TrimSpace(c.Listen) == "" || strings.TrimSpace(c.Data) == "" || c.MaxArtifactBytes < 1 || c.MaxArtifactBytes >= 1<<50 || c.MaxStorageBytes < c.MaxArtifactBytes || c.Downloads < 1 || c.Downloads > 128 || c.TransferTimeout <= 0 || c.TransferTimeout > 24*time.Hour || c.GCInterval < time.Second || c.Retention < time.Second || c.NegativeTTL < 0 || c.NegativeTTL > time.Hour {
		return c, errors.New("invalid server or storage limits")
	}
	_, port, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return c, errors.New("listen must be a host and numeric port")
	}
	if _, err = strconv.ParseUint(port, 10, 16); err != nil {
		return c, errors.New("invalid listen port")
	}
	if c.OfflineGrace < 0 || c.OfflineGrace > 365*24*time.Hour {
		return c, errors.New("offline_grace must be between 0 and 8760h")
	}
	if len(c.Repositories) == 0 || len(c.Repositories) > 256 {
		return c, errors.New("configure 1 to 256 repositories")
	}
	hosts := map[string]bool{}
	seen := map[string]bool{}
	for i := range c.Repositories {
		r := &c.Repositories[i]
		if r.MaxMetadataBytes != 0 && (r.Type != "npm" || r.MaxMetadataBytes < 0 || r.MaxMetadataBytes > 128<<20) {
			return c, fmt.Errorf("max_metadata_bytes requires npm and must be between 0 and 134217728 at index %d", i)
		}
		if r.Downloads < 0 || r.Downloads > 128 {
			return c, fmt.Errorf("invalid downloads at index %d", i)
		}
		packages := r.Type == "npm" || r.Type == "composer"
		if !repoName.MatchString(r.Name) || seen[r.Name] || (!packages && r.Type != "apt" && r.Type != "docker" && r.Type != "alpine") {
			return c, fmt.Errorf("invalid repository name or protocol at index %d", i)
		}
		seen[r.Name] = true
		u, e := url.Parse(r.Upstream)
		if e != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
			return c, fmt.Errorf("invalid upstream at index %d", i)
		}
		if port := u.Port(); port != "" {
			n, err := strconv.ParseUint(port, 10, 16)
			if err != nil || n == 0 {
				return c, fmt.Errorf("invalid upstream port at index %d", i)
			}
		}
		if r.Type == "alpine" && (r.Keyring != "" || r.RequireValidUntil || r.StaleIfError != 0 || u.RawPath != "" || (u.Scheme != "https" && !r.AllowPrivate)) {
			return c, fmt.Errorf("invalid Alpine origin or verification settings at index %d", i)
		}
		if r.PublicURL != "" {
			p, err := url.Parse(r.PublicURL)
			if !packages || err != nil || p.Hostname() == "" || (p.Scheme != "https" && p.Scheme != "http") || p.User != nil || p.RawQuery != "" || p.ForceQuery || p.Fragment != "" || p.RawPath != "" || strings.Contains(p.Path, "..") || strings.ContainsAny(p.Path, "\\%") {
				return c, errors.New("invalid public_url")
			}
			if port := p.Port(); port != "" {
				if n, e := strconv.ParseUint(port, 10, 16); e != nil || n == 0 {
					return c, errors.New("invalid public_url port")
				}
			}
		}
		if err := r.validateRoute(c.Repositories[:i]); err != nil {
			return c, fmt.Errorf("repository %s: %w", r.Name, err)
		}
		if packages || r.Type == "docker" {
			if packages {
				if r.Keyring != "" || r.RequireValidUntil || u.RawPath != "" || (u.Scheme != "https" && !r.AllowPrivate) {
					return c, errors.New("invalid package registry")
				}
			} else if hosts[r.Host] || hosts[""] || (r.Host == "" && len(hosts) > 0) || r.Keyring != "" || r.RequireValidUntil || (u.Path != "" && u.Path != "/") || u.RawPath != "" || (u.Scheme != "https" && !r.AllowPrivate) {
				return c, fmt.Errorf("invalid or duplicate Docker proxy at index %d", i)
			}
			if !packages {
				hosts[r.Host] = true
			}
		}
		if r.StaleIfError < 0 || r.StaleIfError > 24*time.Hour || len(r.Prefetch) > 32 || (len(r.Prefetch) > 0 && r.RefreshInterval < time.Minute) || (len(r.Prefetch) == 0 && r.RefreshInterval != 0) {
			return c, errors.New("invalid stale or prefetch settings")
		}
		if r.MetadataTTL == 0 {
			r.MetadataTTL = time.Minute
		}
		if r.MetadataMaxTTL != 0 && (r.Type != "npm" || r.MetadataMaxTTL < r.MetadataTTL || r.MetadataMaxTTL > 24*time.Hour) {
			return c, fmt.Errorf("metadata_max_ttl requires npm and a duration between metadata_ttl and 24h at index %d", i)
		}
		if r.MetadataTTL < 0 || r.MetadataTTL > 24*time.Hour {
			return c, fmt.Errorf("invalid metadata TTL at index %d", i)
		}
	}
	return c, nil
}

var domainLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

func (p *Proxy) validate() error {
	if p.URL != "" {
		u, err := url.Parse(p.URL)
		if err != nil || u.Hostname() == "" || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
			return errors.New("invalid outbound proxy URL")
		}
		switch u.Scheme {
		case "http", "https", "socks5", "socks5h":
		default:
			return errors.New("outbound proxy scheme must be http, https, socks5 or socks5h")
		}
		if u.Port() != "" {
			port, err := strconv.ParseUint(u.Port(), 10, 16)
			if err != nil || port == 0 {
				return errors.New("invalid outbound proxy port")
			}
		}
	}
	for i, value := range p.ExcludeDomains {
		domain := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(value)), "*."), "."), ".")
		if len(domain) > 253 {
			return fmt.Errorf("invalid proxy exclusion at index %d", i)
		}
		for label := range strings.SplitSeq(domain, ".") {
			if !domainLabel.MatchString(label) {
				return fmt.Errorf("invalid proxy exclusion at index %d", i)
			}
		}
		p.ExcludeDomains[i] = domain
	}
	return nil
}

// A trailing slash makes prefix comparisons respect segment boundaries.
var mountPath = regexp.MustCompile(`^(/[a-zA-Z0-9._~-]+)+/?$`)

func (r *Repository) validateRoute(previous []Repository) error {
	r.Host = strings.ToLower(r.Host)
	if r.Host != "" {
		if len(r.Host) > 253 {
			return errors.New("repository hostname too long")
		}
		for label := range strings.SplitSeq(r.Host, ".") {
			if !domainLabel.MatchString(label) {
				return errors.New("invalid repository hostname")
			}
		}
	}
	if r.Path != "" {
		if r.Type == "docker" {
			return errors.New("Docker uses the fixed /v2/ path")
		}
		if r.Path != "/" {
			if len(r.Path) > 4094 || !mountPath.MatchString(r.Path) {
				return errors.New("invalid repository path")
			}
			r.Path = strings.TrimSuffix(r.Path, "/") + "/"
			for part := range strings.SplitSeq(r.Path, "/") {
				if part == "." || part == ".." {
					return errors.New("invalid repository path segment")
				}
			}
			first, _, _ := strings.Cut(r.Path[1:], "/")
			switch first {
			case "repositories", "admin", "healthz", "readyz", "metrics", "v2":
				return errors.New("reserved repository path")
			}
		}
	}
	for _, other := range previous {
		if r.Host != "" && other.Host != "" && other.Host != r.Host {
			continue
		}
		a, b := r.mount(), other.mount()
		// Named routes and Docker occupy reserved namespaces, even on a root mount.
		if a != "" && b != "" && (strings.HasPrefix(a, b) || strings.HasPrefix(b, a)) {
			return fmt.Errorf("route overlaps repository %s", other.Name)
		}
		if r.Host != "" && r.Host == other.Host && (r.Type == "docker" && b == "/" || other.Type == "docker" && a == "/") {
			return fmt.Errorf("root host conflicts with repository %s", other.Name)
		}
	}
	return nil
}

// Existing host-based package registries also serve at the domain root.
func (r Repository) mount() string {
	if r.Path == "" && r.Host != "" && (r.Type == "npm" || r.Type == "composer") {
		return "/"
	}
	return r.Path
}
