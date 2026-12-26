package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/a1383n/bandar/internal/cache"
	"github.com/a1383n/bandar/internal/config"
	"github.com/a1383n/bandar/internal/gateway"
	"github.com/a1383n/bandar/internal/protocols/alpine"
	"github.com/a1383n/bandar/internal/protocols/apt"
	"github.com/a1383n/bandar/internal/protocols/composer"
	"github.com/a1383n/bandar/internal/protocols/npm"
	"github.com/a1383n/bandar/internal/protocols/oci"
	"github.com/a1383n/bandar/internal/protocols/registry"
	"github.com/a1383n/bandar/internal/storage/filesystem"
	"github.com/a1383n/bandar/internal/storage/sqlite"
	"github.com/a1383n/bandar/internal/upstream"
	"golang.org/x/sys/unix"
)

var version = "0.1.0-dev"

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	if err := run(os.Args[1:]); err != nil {
		slog.Error("bandar stopped", "error", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		fmt.Println("Usage: bandar serve [-config path] | version | config validate [-config path]")
		return nil
	}
	command := args[0]
	args = args[1:]
	switch command {
	case "version":
		if len(args) != 0 {
			return errors.New("version takes no arguments")
		}
		fmt.Println(version)
		return nil
	case "config":
		if len(args) == 0 || args[0] != "validate" {
			return errors.New("expected config validate")
		}
		args = args[1:]
	case "serve":
	default:
		return errors.New("unknown command")
	}
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	path := flags.String("config", "bandar.yaml", "configuration file")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	cfg, err := config.Load(*path)
	if err != nil {
		return err
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(cfg.Logging.Level)); err != nil {
		return err
	}
	options := &slog.HandlerOptions{Level: level}
	var handler slog.Handler = slog.NewJSONHandler(os.Stderr, options)
	if cfg.Logging.Format == "text" {
		handler = slog.NewTextHandler(os.Stderr, options)
	}
	slog.SetDefault(slog.New(handler))
	repositories, err := configureRepositories(cfg)
	if err != nil {
		return err
	}
	for _, repo := range repositories {
		defer repo.Client.CloseIdleConnections()
	}
	if command == "config" {
		fmt.Println("configuration valid")
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return serve(ctx, cfg, repositories)
}

func serve(ctx context.Context, cfg config.Config, repositories map[string]cache.Repository) error {
	if err := os.MkdirAll(cfg.Data, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(cfg.Data)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm()&0022 != 0 {
		return errors.New("data directory must be a directory writable only by its owner")
	}
	fd, err := unix.Open(filepath.Join(cfg.Data, ".lock"), unix.O_CREAT|unix.O_RDWR|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	if err = unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return errors.New("cannot obtain exclusive data directory lock")
	}
	blobs, err := filesystem.New(cfg.Data)
	if err != nil {
		return err
	}
	if err = blobs.CleanStaging(); err != nil {
		return err
	}
	for _, name := range []string{"metadata.db", "metadata.db-wal", "metadata.db-shm", "metadata.db-journal"} {
		if info, err := os.Lstat(filepath.Join(cfg.Data, name)); err == nil {
			if !info.Mode().IsRegular() {
				return errors.New("unsafe metadata file")
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	metadata, err := sqlite.Open(ctx, filepath.Join(cfg.Data, "metadata.db"))
	if err != nil {
		return err
	}
	defer metadata.Close()
	if err = blobs.SetLimits(cfg.MaxArtifactBytes, cfg.MaxStorageBytes); err != nil {
		return err
	}
	engine := cache.New(blobs, metadata, cfg.Downloads, cfg.TransferTimeout)
	engine.QueueLimit = cfg.QueueSize
	engine.QueueTimeout = cfg.QueueTimeout
	engine.NegativeTTL = cfg.NegativeTTL
	defer engine.Close()
	handler := &gateway.Handler{Monitor: gateway.Monitor{Data: cfg.Data, Version: version, Capacity: cfg.MaxStorageBytes, Inventory: metadata.Inventory}, AdminToken: os.Getenv("BANDAR_ADMIN_TOKEN"), AccessLog: cfg.Logging.Access, Engine: engine, Repositories: repositories, Usage: blobs.Usage, MaxArtifactBytes: cfg.MaxArtifactBytes}
	sweep := func(ctx context.Context) error {
		start := time.Now()
		before := blobs.Usage()
		defer func() { handler.Monitor.GC.Observe(time.Since(start)) }()
		retention := cfg.Retention
		if blobs.Usage() >= cfg.MaxStorageBytes-cfg.MaxStorageBytes/10 {
			retention = 0
		}
		if err := metadata.PruneExpired(ctx, time.Now(), retention, cfg.OfflineGrace); err != nil {
			return err
		}
		removed, err := blobs.SweepOrphans(func(digest string) (bool, error) { return metadata.Referenced(ctx, digest) })
		accountingErr := blobs.SetLimits(cfg.MaxArtifactBytes, cfg.MaxStorageBytes)
		if accountingErr != nil {
			return errors.Join(err, accountingErr)
		}
		if err == nil {
			handler.Monitor.GCBytes.Add(uint64(max(0, before-blobs.Usage())))
			engine.Stats.GarbageCollections.Add(1)
			engine.Stats.CollectedBlobs.Add(uint64(removed))
			slog.Info("storage sweep", "orphan_blobs_removed", removed, "used_bytes", blobs.Usage())
		}
		return err
	}
	if err = sweep(ctx); err != nil {
		return err
	}
	// Compiling the embedded SQLite runtime leaves a large temporary heap.
	// Return it once before accepting traffic, outside the request path.
	debug.FreeOSMemory()
	server := &http.Server{Addr: cfg.Listen, Handler: handler, ConnState: handler.Monitor.ConnState, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 60 * time.Second, WriteTimeout: cfg.TransferTimeout + 2*cfg.QueueTimeout + time.Minute, MaxHeaderBytes: 16 << 10}
	listener, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	gcCtx, cancelGC := context.WithCancel(ctx)
	inventoryDone := make(chan struct{})
	go func() { defer close(inventoryDone); handler.Monitor.Watch(gcCtx) }()
	defer func() { cancelGC(); <-inventoryDone }()
	warmDone := make(chan struct{})
	go func() {
		defer close(warmDone)
		if !cfg.OfflineOnly {
			prefetch(gcCtx, cfg, repositories, engine.Refresh)
		}
	}()
	defer func() { cancelGC(); <-warmDone }()
	gcDone := make(chan struct{})
	defer func() { cancelGC(); <-gcDone }()
	go func() {
		defer close(gcDone)
		ticker := time.NewTicker(cfg.GCInterval)
		defer ticker.Stop()
		for {
			select {
			case <-gcCtx.Done():
				return
			case <-ticker.C:
				engine.Maintain(func() {
					if err := sweep(gcCtx); err != nil && gcCtx.Err() == nil {
						slog.Error("storage sweep failed", "error", err)
					}
				})
			}
		}
	}()
	result := make(chan error, 1)
	go func() { result <- server.Serve(listener) }()
	slog.Info("started Bandar", "listen", listener.Addr().String())
	select {
	case err = <-result:
		return err
	case <-ctx.Done():
		slog.Info("shutting down Bandar")
		shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err = server.Shutdown(shutdown); err != nil {
			_ = server.Close()
			return err
		}
		if err = <-result; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

func configureRepositories(cfg config.Config) (map[string]cache.Repository, error) {
	var proxy *url.URL
	if cfg.Proxy.URL != "" {
		var err error
		proxy, err = url.Parse(cfg.Proxy.URL)
		if err != nil {
			return nil, errors.New("invalid outbound proxy URL")
		}
	}
	if token := os.Getenv("BANDAR_ADMIN_TOKEN"); token != "" && len(token) < 32 {
		return nil, errors.New("BANDAR_ADMIN_TOKEN requires at least 32 bytes")
	}
	repositories := make(map[string]cache.Repository, len(cfg.Repositories))
	for _, repo := range cfg.Repositories {
		origin, err := url.Parse(repo.Upstream)
		if err != nil {
			return nil, err
		}
		limit := repo.Downloads
		if limit == 0 {
			limit = 16
		}
		limit = min(cfg.Downloads, limit)
		client := upstream.ClientWithProxy(repo.AllowPrivate, limit, proxy, cfg.Proxy.ExcludeDomains)
		aptPolicy := apt.Adapter{MetadataTTL: repo.MetadataTTL, RequireValidUntil: repo.RequireValidUntil}
		var trust string
		if repo.Keyring != "" {
			trust, err = aptPolicy.Keyring(repo.Keyring)
			if err != nil {
				return nil, fmt.Errorf("repository %s: %w", repo.Name, err)
			}
		}
		identity := fmt.Sprintf("%s %s keyring=%s expiry=%t private=%t ttl=%s", repo.Name, origin.String(), trust, repo.RequireValidUntil, repo.AllowPrivate, repo.MetadataTTL)
		metrics := new(cache.RepositoryMetrics)
		var protocol cache.Protocol = aptPolicy
		if repo.Type == "alpine" {
			protocol = alpine.Adapter{MetadataTTL: repo.MetadataTTL}
			client.Transport = alpine.Transport{RoundTripper: client.Transport}
			identity = "alpine-v1 " + identity
		}
		if repo.Type == "npm" || repo.Type == "composer" {
			var format registry.Format = npm.Format{}
			client.Transport = registry.PublicTransport{RoundTripper: client.Transport}
			if repo.Type == "composer" {
				format = composer.Format{}
				client.CheckRedirect = composer.Redirect
			}
			adapter := registry.Adapter{MaxTTL: repo.MetadataMaxTTL, Format: format, Origin: origin, TTL: repo.MetadataTTL, MaxMetadataBytes: repo.MaxMetadataBytes}
			protocol = adapter
			if repo.Type == "npm" && adapter.MetadataLimit() != 64<<20 {
				identity += fmt.Sprintf(" metadata_limit=%d", adapter.MetadataLimit())
			}
			identity = repo.Type + "-v1 " + identity
		}
		if repo.Type == "docker" {
			protocol = oci.Adapter{MetadataTTL: repo.MetadataTTL}
			client = oci.ClientWithObserver(client, metrics.Token)
			identity = "docker-v2 " + identity
		}
		for _, path := range repo.Prefetch {
			if !gateway.ValidTarget(protocol, path) {
				return nil, fmt.Errorf("invalid prefetch target for %s", repo.Name)
			}
		}
		repositories[repo.Name] = cache.Repository{OfflineOnly: cfg.OfflineOnly, OfflineGrace: cfg.OfflineGrace, Path: repo.Path, PublicURL: repo.PublicURL, Host: repo.Host, Metrics: metrics, StaleIfError: repo.StaleIfError, Identity: identity, Origin: origin, Client: client, Protocol: protocol, Slots: make(chan struct{}, limit)}
	}
	return repositories, nil
}

// A single background worker shares foreground download and lifecycle limits.
func prefetch(ctx context.Context, cfg config.Config, repos map[string]cache.Repository, refresh func(context.Context, cache.Repository, string) error) {
	next := map[string]time.Time{}
	for {
		var earliest time.Time
		for _, r := range cfg.Repositories {
			if len(r.Prefetch) == 0 {
				continue
			}
			if !time.Now().Before(next[r.Name]) {
				for _, path := range r.Prefetch {
					if ctx.Err() != nil {
						return
					}
					if err := refresh(ctx, repos[r.Name], path); err != nil && ctx.Err() == nil {
						slog.Warn("prefetch failed", "repository", r.Name)
					}
				}
				next[r.Name] = time.Now().Add(r.RefreshInterval)
			}
			if earliest.IsZero() || next[r.Name].Before(earliest) {
				earliest = next[r.Name]
			}
		}
		if earliest.IsZero() {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Until(earliest)):
		}
	}
}
