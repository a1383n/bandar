# Project status

[npm metadata](../registries.md#npm-metadata-traffic) uses gzip, isolated
install variants, conditional shared archive lookups and optional adaptive
freshness. See [measurements and verification](plans/npm-bandwidth.md).

[Standard npm tarball paths](../registries.md#existing-projects-and-rollback) now
resolve through package metadata. A local npm ci run verified byte-identical
lockfile contents and one archive fetch across standard and generated links.

npm metadata now has a [configurable 64 MiB default](../registries.md#operation-and-limits)
across fetch, archive resolution and rendering. Oversize warnings report
the limit and either Content-Length or a lower bound for streamed bodies.

Repository fetch warnings include an `error` field with upstream HTTP status,
transport diagnostics or validation details. Transport errors omit raw URLs
and response text. Clients still receive a generic 502 on these failures.

## Offline cache

[Offline mode](../configuration.md#offline-use) covers automatic outages and
forced local operation. The local npm test reopens SQLite and serves both
metadata and an archive after disconnection. [Checks and limits](plans/offline-cache.md)
include download accounting and load measurements.

## Download queues on dev

[Admission settings](../configuration.md) default to 32 downloads globally
and 16 per repository. Explicit global limits still apply. Downloads and
registry metadata rendering have separate bounded queues. See the
[burst results](plans/download-queue.md).

## Repository routing on dev

[Custom paths and hosts](../configuration.md#repository-routing) support
multiple archives on one domain. Beta 3 predates this change. Local tests
cover path replacement, host isolation and registry links. See the
[verification record](plans/repository-routes.md).

## Local repository configuration

The [quick start](../../README.md#quick-start) embeds YAML in Compose.
The [configuration reference](../configuration.md) covers both setups.
A source checkout uses a Git-ignored
`bandar.yaml` for both the standalone CLI and `compose.yaml`. [Production](../production.md)
and [pilot](PILOT.md) deployments share the same template. Use separate
projects and volumes. See the [migration plan](plans/single-config.md).

## Release baseline

[Beta 3](https://github.com/a1383n/bandar/releases/tag/v0.1.0-beta.3)
includes all five [repository types](../../README.md#supported-repositories).
Compose reads the operator’s local `bandar.yaml`. See the [pilot configuration](../../bandar.example.yaml)
for the combined setup and [measurements](../performance.md) for the local
benchmark method. The [documentation refresh](plans/repository-docs.md)
separates historical measurements from current guidance.

The [release run](https://github.com/a1383n/bandar/actions/runs/51187696206)
passed verification, image and publication jobs. The Linux amd64 image
`ghcr.io/a1383n/bandar:0.1.0-beta.3` has digest
`sha256:62dfb2950e2a48b367dd6d0c6dbef9b6c6b79a7a851775f4ac64d98b8df9d81d`.
The local upgrade rehearsal used the Beta 2 candidate cache, read it without
the origin and restored its snapshot. Verify anonymous image pulls during [public launch](MAINTAINERS.md#public-launch-checks).

## Dependencies after the pilot build

[Dependabot updates 1–7](plans/dependabot-1-7.md) keep Go 1.26.12 as the
module baseline. Docker builds use Go 1.27.5 and Alpine 3.25. SQLite now
uses go-sqlite3 v0.39.0 with go-sqlite3-wasm/v6. The original local pilot
archive predates these changes. Build a fresh image for updated trials.

## Local beta 2 candidate

The [pilot guide](PILOT.md) covers isolated deployment and rollback.
[Local checks](plans/beta-2-pilot.md) include online vulnerability scans,
seven upstream probes and a beta.1 upgrade rehearsal. Long-running field validation remains pending.

## Alpine preview

The [implementation plan](plans/alpine.md), [trust boundary](../adr/0007-alpine.md)
and [operator guide](../alpine.md) cover the optional path-based apk proxy.
On Linux x86_64, Alpine 3.22 and 3.23 used the official main and community
APKINDEX.tar.gz files and installed jq in two clean client roots. A separate
network-isolated apk-tools 3 fixture exercised signed Packages.adb, a shared
package download, a version upgrade, client rejection of corrupt bytes and
recovery after targeted invalidation. The aarch64 path has synthetic coverage
only. Server-side signature verification is outside the Alpine adapter.

In a five-iteration linux/amd64 benchmark with a local origin and a discard
writer, 64 KiB and 4 MiB package fills allocated about 121 KB per operation.
Warm hits allocated about 42 KB per operation for both sizes. These are Go
allocations, not peak resident memory or network throughput.

## npm and Composer preview

The [implementation plan](plans/npm-composer.md), [link decision](../adr/0006-registry-links.md)
and [operator guide](../registries.md) cover the public registry adapters.
Opt-in fixture installs and lockfile replays passed with npm 12.0.2, Yarn
Classic 1.22.22, pnpm 12.4.2, Bun 1.5.0 and Composer 2.10.1. The fixture
also exercised npm view/search/update and Composer show/search/update.
Linux amd64 live requests through Bandar returned miss then hit for
is-number 7.0.0 and psr/log archives. Both search APIs and scoped npm
metadata for @types/lodash returned HTTP 200.

Integration checks cover concurrent downloads, wrong SHA-512, path and host
rendering, stale digest fallback, and refusal of stale metadata with global grace disabled. The fixture
uses synthetic packages. Full project migrations, isolated network enforcement,
long-running load and memory profiling remain open.

The [contribution guide](../../CONTRIBUTING.md), [support guide](../../SUPPORT.md)
and [security policy](../../SECURITY.md) cover public participation.
GitHub issue forms, a pull request template and weekly Dependabot checks
are configured in the repository. Use the [private security report](../../SECURITY.md) for vulnerabilities.
See the [maintainer checklist](MAINTAINERS.md) for launch checks.

See [beta notes](BETA.md) and [short compatibility checks](plans/beta-check.md).

APT now checks both SHA256 and SHA512 records for duplicate entries, malformed
digests and inconsistent sizes before selecting the strongest index digest.
See the [local rehearsal and remaining checks](plans/beta-check.md#final-local-rehearsal).

GET / shows the running version and the five supported repository types.
The active routes depend on the loaded configuration. Automated probes continue to use /healthz and /readyz.

## Monitoring

The [monitoring guide](../../monitoring/README.md) covers 54 Prometheus families
and a Grafana dashboard. See [checks](plans/metrics.md).

## Reliability review

[Findings and measurements](plans/reliability-review.md) cover cache repair,
loopback Compose defaults, bounded burst handling and failure recovery.
Use `make stress` for local bursts. That build measured about 31 MiB
idle after startup. The older measurements below predate this change.

## Docker proxy preview

Optional Docker origins serve read-only pulls alongside APT. See the
[operator guide](PROXY_PREVIEW.md) and [development checks](plans/proxy-preview.md).
[Verification and limits](plans/docker-proxy.md) include a local Docker
Engine pull. A Docker Hub manifest probe passed. Full live layer pulls remain open.

## Development preview

The CLI serves configured repositories through a shared cache. Unit and integration tests verify
filesystem publication, SQLite persistence, concurrent miss coalescing, HTTP
range and HEAD responses, repository path and redirect restrictions, revalidation,
negative caching, and shared blob retention. The local APT client test exercises
signed metadata, update, package download, and repeat download with the origin
offline. The default source build reports `0.1.0-dev`.

Optional HTTP, HTTPS and SOCKS5 outbound proxy routing is configurable through
YAML or environment variables. Domain exclusions retain direct dialing.
Logs default to JSON at info level. YAML and environment settings can select
text output and debug, info, warn, or error verbosity.

Access logs on dev default to enabled. Both formats record method, host,
escaped path, selected repository, status, duration and cache result.
Set `logging.access: false` to opt out. Health, readiness and metrics
endpoints are excluded. See the [verification record](plans/access-logs.md).

## Release automation

The [beta release workflow](RELEASES.md) runs after CI verification on
`master`. Local verification covered the initial beta, the next beta after a
fix, documentation-only changes, and the version embedded in the amd64 image.

## Release gaps

- Signed Release and selected canonical index verification are implemented with
  a configured binary keyring and `gpgv`. The client still verifies package
  checksums. There is no package-to-index catalog, full PDiff chain validation,
  or client session snapshot across mutable paths. The live smoke checks passed;
  an actual mirror rollover still needs observation.
- Unclassified resources use a size-limited bypass and require a known upstream length.
  Private origins requiring credentials are unsupported. Background refresh
  is opt-in for explicitly configured cache paths.
- Sweeps require quiescence. Sustained activity can defer GC. The capacity
  limit covers blobs and staged writes. SQLite files and verifier scratch
  files are outside that accounting. Process interruption, staging ENOSPC and v1 migration have regression
  tests. Device-level failures and busy-service GC still need broader tests.
- Automated publication targets Linux amd64. Native ARM64 validation remains open.

## Earlier APT verification

Formatting, vet, unit and integration tests, and race detection passed. The
integration suite exercised 52.2% of statements across internal packages under
the coverage command. The separately enabled APT end-to-end test passed.
CGO-disabled Linux amd64 and arm64 builds succeeded. The amd64 CLI validated
the example config. Docker Compose started the service as UID 65532 and
reported it healthy on port 8088. The image contained the CA bundle
and gpgv, and Docker reported a size of 32.9 MB.

## Scan history

The online Go source scan passed for the dependency update. See the
[verification notes](plans/dependabot-1-7.md). Repeat the scan on new
revisions. Compose defaults to `bandar:local`. CI tests a local source build.

## Live APT verification

The [live APT procedure](LIVE_APT.md) passed for Ubuntu noble/noble-updates
through archive.ubuntu.com and Debian trixie/trixie-updates through the OVH
Debian mirror. In both cases APT verified metadata, downloaded hello, and
downloaded identical bytes on a cache hit without another upstream request.
A subsequent update contacted upstream with unchanged updates metadata.
The default Debian CDN stalled in this environment and the test was retried
against alternate mirrors.

The deterministic signed fixture test passed with two Release generations
and a revised Packages index. APT accepted the changed signed bytes, fetched
the revised index, and downloaded the package. Live mirror rollover has not
yet been observed.

## Measurements

Historical results below predate the SQLite driver upgrade. For a newer
reference and workload descriptions see [performance](../performance.md).

On linux/amd64, Intel Core i7-8700K, Go 1.26.8, a temporary local storage
directory and loopback fixtures, the 200 ms benchmark runs measured:

| Workload | Result |
| --- | --- |
| Warm HTTP cache hit, 8-byte response, recorder | 71.9 µs/op, 9.1 KB/op, 66 allocs/op |
| SQLite metadata lookup | 50.0 µs/op |
| Blob publication, 1 MiB and 16 MiB | 421 and 400 MB/s, approximately 35 KB allocated per operation |
| SHA-256, 1 MiB | 449 MB/s |

One empty-database startup took 344 ms from process launch to the listening log.
Idle process RSS after one second was 117,340 KiB. An interpreter experiment
reduced startup to 95 ms and RSS to 59,948 KiB while increasing the warm hit to
729 µs/op. The compiled runtime was retained. The idle memory target remains
open. These measurements do not establish production throughput or image size.

## Next release task

Follow the [roadmap](ROADMAP.md) for mixed workloads, client coverage,
storage recovery and upgrade validation.
