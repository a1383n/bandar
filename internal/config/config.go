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
	Keyring           string        `yaml:"keyring"`
	RequireValidUntil bool          `yaml:"require_valid_until"`
	Name              string        `yaml:"name"`
	Type              string        `yaml:"type"`
	Upstream          string        `yaml:"upstream"`
	MetadataTTL       time.Duration `yaml:"metadata_ttl"`
	AllowPrivate      bool          `yaml:"allow_private"`
}

type Config struct {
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
	c := Config{Listen: "127.0.0.1:8080", Data: "./data", MaxArtifactBytes: 1 << 30, MaxStorageBytes: 20 << 30, Downloads: 8, NegativeTTL: 30 * time.Second, TransferTimeout: 5 * time.Minute, GCInterval: time.Hour, Retention: 30 * 24 * time.Hour}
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
	if len(c.Repositories) == 0 || len(c.Repositories) > 256 {
		return c, errors.New("configure 1 to 256 repositories")
	}
	seen := map[string]bool{}
	for i := range c.Repositories {
		r := &c.Repositories[i]
		if !repoName.MatchString(r.Name) || seen[r.Name] || r.Type != "apt" {
			return c, fmt.Errorf("invalid repository name or protocol at index %d", i)
		}
		seen[r.Name] = true
		u, e := url.Parse(r.Upstream)
		if e != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
			return c, fmt.Errorf("invalid upstream at index %d", i)
		}
		if r.MetadataTTL == 0 {
			r.MetadataTTL = time.Minute
		}
		if r.MetadataTTL < 0 || r.MetadataTTL > 24*time.Hour {
			return c, fmt.Errorf("invalid metadata TTL at index %d", i)
		}
	}
	return c, nil
}
