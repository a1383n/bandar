# Reliability review at 6c94aaf

Review public APT and Docker reads, controls, lifecycle and delivery automation
against [the architecture](../../architecture/overview.md) and ADRs 1–4.
No publication. Keep shared disk layout and fail closed on unverified content.

1. Record baselines and reproduce storage, metadata and HTTP failures.
2. Fix confirmed defects with regression tests. Verify concurrent fills,
   aborted requests, scoped cache policy and reader safety.
3. Run isolated loopback bursts at 100 and 1,000 clients, abrupt termination,
   storage exhaustion, make check, APT fixtures and a local build.

Accept correct bytes or explicit bounded failures, clean staging on restart
and no duplicated successful fill for a shared key. Measure additional disk
verification cost. Document platform, durability and live-service limits.

## Findings and fixes

Reviewed command startup, config, HTTP gateway and controls, public upstream
policy, both protocol adapters, cache, filesystem, SQLite, Compose and CI.
Locations refer to the reviewed working tree. No critical issue was confirmed.

| Severity | Location | Trigger, impact and action |
| --- | --- | --- |
| High | internal/storage/filesystem/store.go, Open and open, around 287 | Reproduced HTTP 200 with wrong or truncated bytes after changing an already cached file. Check file identity and digest before use, then atomically repair verified bytes. See [ADR 5](../../adr/0005-blob-recovery.md). |
| High | compose.yaml:6 | Default publication exposed unauthenticated proxy and metrics to every IPv4 interface despite the loopback documentation. Bind to 127.0.0.1 by default. Set BANDAR_BIND explicitly for LAN access. |
| Medium | internal/cache/engine.go:103 and internal/gateway/handler.go:168 | Removing a cached file left repeated 503 responses until expiry. Retry once without validators, rejecting 304 during repair. |
| Medium | internal/cache/engine.go:247,351 | Conflicting Docker digests on 304 could renew stale content. Unusual private directive spacing or excessive Age could allow shared reuse. Reject contradictions and unsafe reuse. |
| Medium | internal/protocols/apt/apt.go:168,294 | A zero timestamp looked like an absent expiry and duplicate commitments could overwrite the selected checksum. Reject ambiguous inputs and recheck signed expiry before committing and serving. |
| Medium | internal/storage/filesystem/store.go, Delete | Removing a blob left its reservation charged. Release bytes exactly once on successful deletion. Production GC still reconciles accounting under the exclusive lease. |
| Medium | internal/gateway/admin.go:50 | A local reverse proxy could make a forwarded request appear local. Reject Forwarded and X-Forwarded-For even with valid credentials. Keep /admin/ out of proxy routes. |
| Medium | cmd/bandar/main.go:175 | Temporary SQLite compilation allocations kept idle RSS high. Return unused heap pages once before opening the listener. |
| Medium | .github/workflows/ci.yml:17 | The older scanner panicked with newer Go syntax during the preview. Pin govulncheck v1.9.0. |
| Low | internal/config/config.go:146 and internal/gateway/handler.go:217 | Invalid upstream ports failed only during requests. Reject them at load. Send Retry-After on busy responses. |

## Verification

Linux amd64, Core i7-8700K, Go 1.27.5. Baseline 6c94aaf. Loopback tests used
temporary data on tmpfs. No production storage, Git publication or deployment.
The pre-fix recovery test returned 200 with wrong bytes, 200 with one byte
and 503 after removal. All three cases passed after repair.

Example make stress run, 64 KiB bodies, four download slots, 75 ms origin
delay and a reused HTTP transport. Each phase released all callers together.
Latency includes connection setup and reading responses. Distinct requests
used different URLs with identical content to test deduplication.

| Clients | Mode | HTTP 200 | HTTP 503 | Origin calls | p95 ms |
| ---: | --- | ---: | ---: | ---: | ---: |
| 100 | Single cold key | 100 | 0 | 1 | 102.7 |
| 100 | Single warm key | 100 | 0 | 0 | 19.8 |
| 100 | Distinct cold keys | 4 | 96 | 4 | 16.7 |
| 1000 | Single cold key | 1000 | 0 | 1 | 296.4 |
| 1000 | Single warm key | 1000 | 0 | 0 | 152.1 |
| 1000 | Distinct cold keys | 4 | 996 | 4 | 101.1 |

Distinct-key latency includes rejected work. Counts vary as slots become
available. Clients must retry. A previous 1000-key burst accepted five calls.
No unlimited queue was added. This is a burst test, not sustained throughput.

- make check, make e2e, make stress and the burst test under the race detector.
  Covered truncated streams, client cancellation, shared leases, outage and
  recovery, signed APT rollover, SQLite v1 migration and repeated reopen.
- Killed a disposable Bandar process after observing nonempty staging. On
  restart staging was empty and the next two reads used one complete refill.
  A read-only, network-disabled test container with a 4 MiB tmpfs returned
  actual ENOSPC during an 8 MiB write, released its reservation, removed
  staging and accepted a subsequent write. This does not simulate power loss
  or an interrupted device flush.
- Live Ubuntu noble and Debian trixie via OVH verified signed updates and
  a second hello download without upstream requests. No live rollover.
  Docker pulled Alpine through Abrha. Two auxiliary requests returned 404.
- CPU profiles and three 500 ms runs of BenchmarkCacheHit (8-byte HTTP
  recorder, no network) measured 72.6–76.4 microseconds/op before and
  68.7–74.2 after read verification, 57 vs 58 allocations. Profiles included
  SQLite runtime compilation. No throughput improvement is claimed.
- Fresh data directories and identical preview config, two separate process
  launches per build. Linux VmRSS one second after the listening log measured
  129724 and 125256 KiB before, 31624 and 31480 KiB after. Time to listen
  was 352/396 ms before and 389/362 ms after. Peak RSS during startup and
  prolonged load remains uncharacterized.
- Checked Linux amd64 and arm64 cross-builds, configuration, both Compose
  bind modes, release script syntax, go mod verify and govulncheck v1.9.0
  using a local 4999-entry advisory snapshot. No local findings. A current
  online scan and ARM64 execution remain release checks.
