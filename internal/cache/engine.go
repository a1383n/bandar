package cache

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/a1383n/bandar/internal/core"
)

type packageRegistry interface {
	ArchiveSource(string) string
	InstallVariant() string
	MetadataLimit() int64
	Target(string, func(string) ([]byte, error)) (*url.URL, error)
	SearchURL(string) (*url.URL, error)
}

func metadataLimit(repo Repository) int64 {
	if a, ok := repo.Protocol.(packageRegistry); ok {
		return a.MetadataLimit()
	}
	return 2 << 20
}

func readMetadata(response *http.Response, limit int64) ([]byte, error) {
	if response.ContentLength > limit {
		return nil, fmt.Errorf("repository metadata exceeds size limit: Content-Length %d bytes, limit %d bytes", response.ContentLength, limit)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("repository metadata exceeds size limit: received at least %d bytes, limit %d bytes", len(body), limit)
	}
	if err != nil {
		return nil, fmt.Errorf("read metadata: %s", transportReason(err))
	}
	return body, nil
}

type Blobs interface {
	PutSized(context.Context, io.Reader, *core.Digest, int64) (core.Blob, error)
	Open(context.Context, core.Digest) (io.ReadCloser, error)
}

type Protocol interface {
	core.Protocol
	Metadata(string) bool
	IndexIntegrity(context.Context, string, func(string) ([]byte, error)) (core.Integrity, error)
	ValidateMetadata(context.Context, string, []byte, func(string) ([]byte, error)) (time.Time, error)
}

type responseVerifier interface {
	ResponseDigest(string, http.Header) (core.Digest, error)
}

type Repository struct {
	// Request-local metadata selection. Archive keys never depend on Accept.
	MetadataVariant string
	ArchiveEntry    *core.CacheEntry
	OfflineOnly     bool
	OfflineGrace    time.Duration
	Path            string // Public mount prefix, independent of cache identity.
	PublicURL       string
	Host            string
	StaleIfError    time.Duration
	Metrics         *RepositoryMetrics
	Slots           chan struct{}
	Identity        string
	Origin          *url.URL
	Client          *http.Client
	Protocol        Protocol
}

type flight struct {
	waiters    int
	cancelWait context.CancelFunc
	done       chan struct{}
	entry      core.CacheEntry
	err        error
}

type Stats struct {
	IntegrityFailures, GarbageCollections, CollectedBlobs                  atomic.Uint64
	Hits, Misses, Coalesced, Upstream, Failures, Revalidations, Downloaded atomic.Uint64
}

type Engine struct {
	QueueLimit   int
	QueueTimeout time.Duration
	queue        []*ticket
	NegativeTTL  time.Duration
	lifecycle    sync.RWMutex
	blobs        Blobs
	metadata     core.MetadataStore
	ctx          context.Context
	cancel       context.CancelFunc
	timeout      time.Duration
	slots        chan struct{}
	mu           sync.Mutex
	flights      map[core.CacheKey]*flight
	workers      sync.WaitGroup
	Stats        Stats
}

func New(blobs Blobs, metadata core.MetadataStore, downloads int, timeout time.Duration) *Engine {
	ctx, cancel := context.WithCancel(context.Background())
	return &Engine{NegativeTTL: 30 * time.Second, blobs: blobs, metadata: metadata, ctx: ctx, cancel: cancel, timeout: timeout, slots: make(chan struct{}, downloads), flights: make(map[core.CacheKey]*flight)}
}

func (e *Engine) Close() {
	e.mu.Lock()
	e.cancel()
	e.mu.Unlock()
	e.workers.Wait()
}

func (e *Engine) RecordDownload(ctx context.Context, entry core.CacheEntry) error {
	return e.metadata.RecordDownload(ctx, entry)
}

func (e *Engine) Open(ctx context.Context, entry core.CacheEntry) (io.ReadCloser, error) {
	return e.blobs.Open(ctx, entry.Blob.Digest)
}

func (e *Engine) Resolve(ctx context.Context, repo Repository, path string) (core.CacheEntry, string, error) {
	entry, result, err := e.resolve(ctx, repo, path, normal)
	// A full document also supports installation. During an outage, allow
	// clients to use an existing full cache without changing its variant.
	if repo.MetadataVariant != "" && errors.Is(err, errUnavailable) && !errors.Is(err, core.ErrIntegrity) {
		repo.MetadataVariant = ""
		repo.OfflineOnly = true
		if full, state, fallbackErr := e.resolve(ctx, repo, path, normal); fallbackErr == nil && full.Status == http.StatusOK {
			return full, state, nil
		}
	}
	return entry, result, err
}

type resolution uint8

const (
	normal resolution = iota
	refresh
	repair
)

// Repair retries a damaged hit once without relying on upstream validators.
func (e *Engine) Repair(ctx context.Context, repo Repository, path string) (core.CacheEntry, string, error) {
	return e.resolve(ctx, repo, path, repair)
}

func (e *Engine) resolve(ctx context.Context, repo Repository, path string, mode resolution) (entry core.CacheEntry, result string, err error) {
	if repo.Metrics != nil {
		defer func() { repo.Metrics.record(result, err) }()
	}
	key := core.CacheKey{Repository: repo.Identity, Path: path}
	if repo.MetadataVariant != "" && repo.Protocol.Metadata(path) {
		key.Variant = repo.MetadataVariant
	}
	policy := repo.Protocol.Policy(key)
	if policy.Mode == core.CacheReject || policy.Mode == core.CacheBypass {
		return core.CacheEntry{}, "none", core.ErrNotFound
	}
	old, err := e.metadata.Get(ctx, key)
	if mode == normal && err == nil && time.Now().Before(old.ExpireAt) {
		e.Stats.Hits.Add(1)
		if old.Status == 404 && repo.Metrics != nil {
			repo.Metrics.Negative.Add(1)
		}
		return old, "hit", nil
	}
	if err != nil && !errors.Is(err, core.ErrNotFound) {
		return old, "none", err
	}
	if repo.OfflineOnly {
		if mode == normal && canFallback(repo, policy, old, errUnavailable, time.Now()) {
			return old, "stale", nil
		}
		return old, "miss", errUnavailable
	}
	// Resolve the dependency before reserving an archive slot. Even a single
	// download slot can serve multiple archive misses without nested admission.
	if a, ok := repo.Protocol.(packageRegistry); ok && policy.Artifact && repo.ArchiveEntry == nil {
		meta := a.ArchiveSource(path)
		if meta == "" {
			return old, "miss", core.ErrNotFound
		}
		item, result, err := e.ResolveArchiveMetadata(ctx, repo, meta)
		if err != nil || result == "stale" {
			if err == nil {
				err = errUnavailable
			}
			if mode == normal && canFallback(repo, policy, old, err, time.Now()) {
				return old, "stale", nil
			}
			return old, "miss", err
		}
		if item.Status != http.StatusOK {
			return old, "miss", core.ErrNotFound
		}
		repo.ArchiveEntry = &item
	}
	e.Stats.Misses.Add(1)
	e.mu.Lock()
	if err := e.ctx.Err(); err != nil {
		e.mu.Unlock()
		return old, "miss", err
	}
	f, exists := e.flights[key]
	if !exists {
		if !e.lifecycle.TryRLock() {
			e.mu.Unlock()
			return old, "miss", ErrBusy
		}
		ticket, err := e.admit(repo.Slots)
		if err != nil {
			e.lifecycle.RUnlock()
			e.mu.Unlock()
			return old, "miss", err
		}
		f = &flight{done: make(chan struct{})}
		waitCtx := e.ctx
		if ticket != nil {
			waitCtx, f.cancelWait = context.WithCancel(e.ctx)
		}
		e.flights[key] = f
		e.workers.Add(1)
		go e.run(waitCtx, ticket, f, repo, key, policy, mode)
	} else {
		e.Stats.Coalesced.Add(1)
	}
	f.waiters++
	e.mu.Unlock()
	select {
	case <-ctx.Done():
		e.mu.Lock()
		// Abandon only queued work. Active fills still outlive their clients.
		f.waiters--
		if f.waiters == 0 && f.cancelWait != nil && e.flights[key] == f {
			delete(e.flights, key)
			f.cancelWait()
		}
		e.mu.Unlock()
		return old, "miss", ctx.Err()
	case <-f.done:
		if mode == normal && canFallback(repo, policy, f.entry, f.err, time.Now()) {
			return f.entry, "stale", nil
		}
		return f.entry, "miss", f.err
	}
}

var ErrBusy = errors.New("download concurrency exhausted")

func (e *Engine) run(waitCtx context.Context, ticket *ticket, f *flight, repo Repository, key core.CacheKey, policy core.CachePolicy, mode resolution) {
	defer e.workers.Done()
	defer e.lifecycle.RUnlock()
	f.err = e.wait(waitCtx, ticket)
	admitted := f.err == nil
	if ticket != nil {
		e.mu.Lock()
		if admitted {
			f.err = waitCtx.Err()
		}
		f.cancelWait()
		f.cancelWait = nil
		e.mu.Unlock()
	}
	if f.err == nil {
		ctx, cancel := context.WithTimeout(e.ctx, e.timeout)
		f.entry, f.err = e.fetch(ctx, repo, key, policy, mode)
		cancel()
	}
	if f.err != nil {
		e.Stats.Failures.Add(1)
		if errors.Is(f.err, core.ErrIntegrity) {
			e.Stats.IntegrityFailures.Add(1)
		}
	}
	e.mu.Lock()
	if e.flights[key] == f {
		delete(e.flights, key)
	}
	if admitted {
		e.release(repo.Slots)
	}
	close(f.done)
	e.mu.Unlock()
}

func (e *Engine) fetch(ctx context.Context, repo Repository, key core.CacheKey, policy core.CachePolicy, mode resolution) (core.CacheEntry, error) {
	// Recheck because another flight might have finished after the initial lookup.
	old, err := e.metadata.Get(ctx, key)
	if err != nil && !errors.Is(err, core.ErrNotFound) {
		return old, err
	}
	if mode == normal && err == nil && time.Now().Before(old.ExpireAt) {
		return old, nil
	}
	peer := func(path string) ([]byte, error) { return e.metadataPeer(ctx, repo, path) }
	integrity, err := repo.Protocol.IndexIntegrity(ctx, key.Path, peer)
	if err != nil {
		return old, err
	}
	// A newer signed index generation rules out fallback to the previous index.
	if old.Generation != integrity.Generation {
		old.AllowStale = false
	}
	u := *repo.Origin
	u.Path = strings.TrimSuffix(u.Path, "/") + "/" + key.Path
	u.RawPath = ""
	if a, ok := repo.Protocol.(packageRegistry); ok {
		target, err := a.Target(key.Path, func(path string) ([]byte, error) {
			item := repo.ArchiveEntry
			if item == nil || item.Key.Path != path || item.Key.Repository != repo.Identity || item.Status != http.StatusOK {
				return nil, core.ErrNotFound
			}
			f, err := e.Open(ctx, *item)
			if err != nil {
				return nil, err
			}
			defer f.Close()
			return io.ReadAll(io.LimitReader(f, a.MetadataLimit()+1))
		})
		if err != nil {
			return old, err
		}
		u = *target
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return old, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	if policy.Gzip {
		req.Header.Set("Accept-Encoding", "gzip")
	}
	if policy.Accept != "" {
		req.Header.Set("Accept", policy.Accept)
	}
	if mode != normal {
		req.Header.Set("Cache-Control", "no-cache")
	}
	// Legacy mutable entries did not retain the origin's stale directives.
	// Request a full response once instead of granting permission on a 304.
	legacy := repo.OfflineGrace > 0 && !old.CheckedStale && !old.AllowStale
	if !legacy && mode != repair && old.Status == http.StatusOK && old.Generation == integrity.Generation {
		if old.ETag != "" {
			req.Header.Set("If-None-Match", old.ETag)
		}
		if old.LastModified != "" {
			req.Header.Set("If-Modified-Since", old.LastModified)
		}
	}
	response, err := e.do(repo, req)
	if err != nil {
		return old, requestFailure(err, true)
	}
	defer response.Body.Close()
	counter, _ := response.Body.(*bodyCounter)
	if err := upstreamStatus(response); err != nil {
		return old, err
	}
	now := time.Now()
	limits := core.CacheEntry{}
	if response.StatusCode == http.StatusNotModified {
		limits = old
	}
	ttl, err := responseTTL(response.Header, policy, &limits, response.StatusCode == http.StatusNotModified)
	if err != nil {
		return old, err
	}
	switch response.StatusCode {
	case http.StatusNotModified:
		if legacy || mode == repair || old.Status != http.StatusOK || old.Generation != integrity.Generation || (old.ETag == "" && old.LastModified == "") {
			return old, errors.New("unexpected upstream 304")
		}
		if response.Header.Get("ETag") != "" && old.ETag != "" && response.Header.Get("ETag") != old.ETag {
			return old, errors.New("upstream changed validator on 304")
		}
		if verifier, ok := repo.Protocol.(responseVerifier); ok {
			headers := response.Header.Clone()
			if headers.Get("Content-Type") == "" {
				headers.Set("Content-Type", old.ContentType)
			}
			d, err := verifier.ResponseDigest(key.Path, headers)
			if err != nil || (d.Algorithm != "" && d != old.Blob.Digest) {
				return old, core.ErrIntegrity
			}
		}
		old.OriginTTL, old.OriginExpires, old.StableChecks = limits.OriginTTL, limits.OriginExpires, limits.StableChecks
		old.AllowStale = old.AllowStale && permitsFallback(response.Header)
		old.ExpireAt = capExpiry(now.Add(ttl), old.SignedUntil)
		if !old.SignedUntil.IsZero() && !now.Before(old.SignedUntil) {
			return old, errors.New("signed metadata expired")
		}
		if repo.Metrics != nil {
			repo.Metrics.RevalidatedBytes.Add(uint64(max(old.WireBytes, 0)))
		}
		e.Stats.Revalidations.Add(1)
		return old, e.metadata.Put(ctx, old)
	case http.StatusNotFound:
		entry := core.CacheEntry{Key: key, Status: http.StatusNotFound, CreatedAt: now, ExpireAt: now.Add(min(ttl, e.NegativeTTL))}
		if !entry.ExpireAt.After(now) {
			return entry, e.metadata.Delete(ctx, key)
		}
		return entry, e.metadata.Put(ctx, entry)
	case http.StatusOK:
	default:
		return old, fmt.Errorf("upstream returned HTTP %d", response.StatusCode)
	}
	if response.Header.Get("Content-Range") != "" {
		return old, errors.New("partial upstream representation")
	}
	entry := core.CacheEntry{OriginTTL: limits.OriginTTL, OriginExpires: limits.OriginExpires, CheckedStale: true, AllowStale: permitsFallback(response.Header), Key: key, Status: http.StatusOK, CreatedAt: now, ContentType: response.Header.Get("Content-Type"), ContentEncoding: response.Header.Get("Content-Encoding"), ETag: response.Header.Get("ETag"), LastModified: response.Header.Get("Last-Modified")}
	if verifier, ok := repo.Protocol.(responseVerifier); ok {
		d, err := verifier.ResponseDigest(key.Path, response.Header)
		if err != nil {
			return old, err
		}
		if d.Algorithm != "" {
			if policy.ExpectedDigest.Algorithm != "" && d != policy.ExpectedDigest {
				return old, core.ErrIntegrity
			}
			policy.ExpectedDigest = d
		}
	}
	var source io.Reader = response.Body
	if repo.Protocol.Metadata(key.Path) {
		compressed := policy.Gzip && strings.EqualFold(entry.ContentEncoding, "gzip")
		var body []byte
		if compressed {
			body, err = readGzipMetadata(response, metadataLimit(repo))
			entry.ContentEncoding = ""
			response.ContentLength = int64(len(body))
		} else {
			body, err = readMetadata(response, metadataLimit(repo))
		}
		if err != nil {
			return old, err
		}
		if entry.ContentEncoding != "" && entry.ContentEncoding != "identity" {
			return old, errors.New("unexpected metadata content encoding")
		}
		entry.SignedUntil, err = repo.Protocol.ValidateMetadata(ctx, key.Path, body, peer)
		if err != nil {
			return old, fmt.Errorf("%w: %w", core.ErrIntegrity, err)
		}
		if !entry.SignedUntil.IsZero() && !time.Now().Before(entry.SignedUntil) {
			return old, errors.New("signed metadata expired")
		}
		source = bytes.NewReader(body)
	}
	var expected *core.Digest
	if policy.ExpectedDigest.Algorithm != "" {
		expected = &policy.ExpectedDigest
	}
	length := response.ContentLength
	if integrity.Generation != "" {
		if length >= 0 && length != integrity.Size {
			return old, fmt.Errorf("%w: signed index size mismatch", core.ErrIntegrity)
		}
		length = integrity.Size
		expected = &integrity.Digest
		entry.Generation = integrity.Generation
		entry.SignedUntil = integrity.Expires
	}
	if expected != nil {
		entry.ExpectedDigest = *expected
	}
	entry.Blob, err = e.blobs.PutSized(ctx, source, expected, length)
	if err != nil {
		return old, err
	}
	entry.WireBytes = entry.Blob.Size
	if counter != nil {
		entry.WireBytes = counter.n
	}
	if repo.Metrics != nil && entry.WireBytes < entry.Blob.Size {
		repo.Metrics.CompressionSaved.Add(uint64(entry.Blob.Size - entry.WireBytes))
	}
	if policy.MaxTTL > policy.TTL && old.Status == 200 && old.Blob.Digest == entry.Blob.Digest {
		entry.StableChecks = min(old.StableChecks+1, 8)
		ttl, err = responseTTL(response.Header, policy, &entry, false)
		if err != nil {
			return old, err
		}
	}
	e.Stats.Downloaded.Add(uint64(entry.Blob.Size))
	if repo.Metrics != nil {
		repo.Metrics.Downloaded.Add(uint64(entry.Blob.Size))
	}
	if !entry.SignedUntil.IsZero() && !time.Now().Before(entry.SignedUntil) {
		return old, errors.New("metadata expired during download")
	}
	entry.ExpireAt = capExpiry(now.Add(ttl), entry.SignedUntil)
	return entry, e.metadata.Put(ctx, entry)
}

func capExpiry(fresh, signed time.Time) time.Time {
	if !signed.IsZero() && signed.Before(fresh) {
		return signed
	}
	return fresh
}

func freshness(headers http.Header, ttl time.Duration) (time.Duration, error) {
	if len(headers.Values("Set-Cookie")) > 0 {
		return 0, errors.New("upstream sent private response")
	}
	for _, value := range headers.Values("Vary") {
		for name := range strings.SplitSeq(value, ",") {
			if !strings.EqualFold(strings.TrimSpace(name), "Accept-Encoding") {
				return 0, errors.New("unsupported upstream representation variance")
			}
		}
	}
	for _, value := range headers.Values("Cache-Control") {
		for directive := range strings.SplitSeq(value, ",") {
			name, arg, _ := strings.Cut(strings.ToLower(strings.TrimSpace(directive)), "=")
			switch strings.TrimSpace(name) {
			case "private", "no-store":
				return 0, errors.New("upstream disallows shared storage")
			case "no-cache":
				ttl = 0
			case "max-age", "s-maxage":
				seconds, err := strconv.ParseUint(strings.Trim(strings.TrimSpace(arg), `"`), 10, 31)
				if err != nil {
					ttl = 0
				} else {
					ttl = min(ttl, time.Duration(seconds)*time.Second)
				}
			}
		}
	}
	if expires := headers.Get("Expires"); expires != "" {
		if expiration, err := http.ParseTime(expires); err == nil {
			ttl = min(ttl, time.Until(expiration))
		}
	}
	if ages := headers.Values("Age"); len(ages) > 0 {
		age, err := strconv.ParseUint(ages[0], 10, 63)
		if len(ages) != 1 || err != nil || age > uint64(max(ttl, 0)/time.Second) {
			return 0, nil
		}
		ttl -= time.Duration(age) * time.Second
	}
	return max(0, ttl), nil
}

func (e *Engine) metadataPeer(ctx context.Context, repo Repository, path string) ([]byte, error) {
	u := *repo.Origin
	u.Path = strings.TrimSuffix(u.Path, "/") + "/" + path
	u.RawPath = ""
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept-Encoding", "identity")
	response, err := e.do(repo, req)
	if err != nil {
		return nil, fmt.Errorf("fetch related metadata: %w", requestFailure(err, true))
	}
	defer response.Body.Close()
	if err := upstreamStatus(response); err != nil {
		return nil, err
	}
	if response.StatusCode == http.StatusNotFound {
		return nil, core.ErrNotFound
	}
	encoding := response.Header.Get("Content-Encoding")
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("related metadata returned HTTP %d", response.StatusCode)
	}
	if encoding != "" && encoding != "identity" {
		return nil, errors.New("unsupported related metadata encoding")
	}
	if _, err = freshness(response.Header, 0); err != nil {
		return nil, err
	}
	body, err := readMetadata(response, metadataLimit(repo))
	if err != nil {
		return nil, fmt.Errorf("read related metadata: %w", err)
	}
	return body, nil
}

func (e *Engine) do(repo Repository, req *http.Request) (*http.Response, error) {
	for attempt := 0; ; attempt++ {
		e.Stats.Upstream.Add(1)
		started := time.Now()
		response, err := repo.Client.Do(req)
		if m := repo.Metrics; m != nil {
			if attempt > 0 {
				m.Retries.Add(1)
			}
			m.ObserveResponse(response, err, time.Since(started))
			if err == nil {
				response.Body = &bodyCounter{ReadCloser: response.Body, metrics: m}
			}
		}
		// Transport errors can indicate a permanent policy rejection. Let the
		// transport handle safe connection retries and retry explicit status codes.
		if err != nil || attempt == 2 {
			return response, err
		}
		switch response.StatusCode {
		case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		default:
			return response, nil
		}
		wait := time.Duration(1<<attempt)*150*time.Millisecond + time.Duration(rand.IntN(100))*time.Millisecond
		if value := response.Header.Get("Retry-After"); value != "" {
			if seconds, parseErr := strconv.ParseUint(value, 10, 31); parseErr == nil {
				wait = max(wait, time.Duration(seconds)*time.Second)
			} else if date, parseErr := http.ParseTime(value); parseErr == nil {
				wait = max(wait, time.Until(date))
			}
			if wait > 2*time.Second {
				return response, nil
			}
		}
		response.Body.Close()
		timer := time.NewTimer(wait)
		select {
		case <-req.Context().Done():
			timer.Stop()
			return nil, req.Context().Err()
		case <-timer.C:
		}
	}
}

// ReadLease protects the lookup-to-open window and active streams.
func (e *Engine) ReadLease() (release func(), ok bool) {
	if !e.lifecycle.TryRLock() {
		return nil, false
	}
	return e.lifecycle.RUnlock, true
}

// Maintain runs reclamation only when no requests or detached fills own leases.
func (e *Engine) Maintain(operation func()) bool {
	if !e.lifecycle.TryLock() {
		return false
	}
	defer e.lifecycle.Unlock()
	operation()
	return true
}

func (e *Engine) ActiveDownloads() int { return len(e.slots) }

// Bypass forwards only complete, bounded-length public representations. The
// callback owns the downstream write; the engine owns the upstream response.
func (e *Engine) Bypass(ctx context.Context, repo Repository, method, path string, maxBytes int64, serve func(*http.Response)) error {
	if repo.OfflineOnly {
		return errUnavailable
	}
	e.mu.Lock()
	ticket, err := e.admit(repo.Slots)
	e.mu.Unlock()
	if err != nil {
		return err
	}
	if err = e.wait(ctx, ticket); err != nil {
		return err
	}
	defer func() { e.mu.Lock(); e.release(repo.Slots); e.mu.Unlock() }()
	ctx, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()
	u := *repo.Origin
	u.Path = strings.TrimSuffix(u.Path, "/") + "/" + path
	u.RawPath = ""
	search, isSearch := repo.Protocol.(packageRegistry)
	if isSearch {
		target, e := search.SearchURL(path)
		if e != nil {
			return e
		}
		u = *target
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept-Encoding", "identity")
	response, err := e.do(repo, req)
	if err != nil {
		return requestFailure(err, false)
	}
	defer response.Body.Close()
	if err := upstreamStatus(response); err != nil {
		return err
	}
	if response.StatusCode == http.StatusNotFound {
		return core.ErrNotFound
	}
	if isSearch && response.Header.Get("Content-Encoding") != "" && response.Header.Get("Content-Encoding") != "identity" {
		return errors.New("invalid search encoding")
	}
	if isSearch && response.ContentLength < 0 {
		buf, err := io.ReadAll(io.LimitReader(response.Body, min(maxBytes, 2<<20)+1))
		if err != nil || int64(len(buf)) > min(maxBytes, 2<<20) {
			return errors.New("invalid search size")
		}
		response.Body = io.NopCloser(bytes.NewReader(buf))
		response.ContentLength = int64(len(buf))
	}
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Range") != "" ||
		response.ContentLength < 0 || response.ContentLength > maxBytes {
		return errors.New("unsupported bypass representation")
	}
	serve(response)
	return nil
}
