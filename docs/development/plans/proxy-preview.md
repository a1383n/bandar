# APT and Docker development build

Scope the [architecture](../../architecture/overview.md) to public proxies,
without pushes, tags, uploads or stable release claims.

1. Test rollover, concurrent expiry, failure recovery and signed expiration.
2. Add bounded anonymous auth, host routing, cache controls and observability.
3. Exercise refresh scheduling, rate limits and opt-in immutable fallback.
4. Run make check, e2e, benchmarks, local builds and release checks.

Accept when content changes converge, corruption fails closed, admin controls
are disabled by default and old APT configurations still work. Preserve SQLite
schema and shared blobs. Roll back by disabling optional settings before
switching binaries. Track excluded platforms and live tests explicitly.

## Verification and remaining limits

Local development snapshot from e75d914 plus the uncommitted proxy changes.
No release was published. Linux binaries use Go 1.27.5, CGO_ENABLED=0,
-trimpath and -ldflags="-s -w". The local bin/0.1.0-dev directory contains
source hashes, build metadata, a module inventory, archives with license
notices, and verified SHA-256 checksums. No new Go modules were added.
Existing dependency licenses include MIT, Apache-2.0 and BSD terms.

- make check, make e2e, go mod verify and the pinned Go 1.26.12 container
  test suite passed. An initial race in the schedule test counter was fixed
  with atomic access and the scheduler race test passed 20 times.
- Concurrent mutable-tag rollover, signed APT rollover, digest mismatch,
  invalidation under load, control authorization, outage recovery, token
  isolation and 429 propagation were tested against local fixtures.
- Docker Engine pulled library/alpine:latest through docker.abrha.net.
  A direct cache probe repeated the manifest, config and layer reads and
  checked SHA-256. Two ancillary 404 responses did not prevent the pull.
  Docker Hub and a live tag rollover are still unverified.
- Ubuntu noble and Debian trixie (OVH) APT client tests verified updates,
  repeat downloads without upstream requests, and revalidation. Live
  metadata remained unchanged. The default Debian CDN was slow during
  full update testing.
- BenchmarkCacheHit with a 200 ms loopback run on an i7-8700K measured
  72.6 microseconds/op and 8,789 B/op. This is a small HTTP fixture.
- The amd64 Docker image built with Go 1.26.12 passed config, readiness
  and metrics checks. Local image ID
  sha256:8d88af865ae6d187ac792e013442a7ae28551e238326a321a222797815ef8c0f.
  The ARM64 binary cross-built. ARM64 container apk failed with exec
  format error on this amd64 host without emulation. Verify on ARM64 CI.
- govulncheck v1.1.4 failed parsing the newer toolchain. v1.9.0 completed
  with no findings against a local 4,999-entry OSV snapshot. The public
  advisory endpoint returned 403. Recheck current data before release.

The slow default Debian CDN attempt was stopped after the alternate mirror
passed. A combined make live-apt run with BANDAR_DEBIAN_ORIGIN set to
https://debian.mirrors.ovh.net/debian and the Debian archive keyring extracted
from Ubuntu's signed package passed both suites. The example uses that mirror.
