# Bandar (بندر)

**Your packages. Closer to home.**

Bandar is a Linux-first APT pull-through proxy and cache for Debian and Ubuntu.
It uses Go's HTTP stack, a local SHA-256 blob store, and a SQLite WAL index.
The command wires a protocol-aware APT adapter into protocol-independent cache
orchestration. See the [architecture overview](docs/architecture/overview.md).

## Quick start

Requires Go 1.26.8 or a compatible newer toolchain. The Go binary uses a
CGO-free SQLite driver. Install `gpgv` if configuring server-side verification.

```sh
make build
./bin/bandar config validate -config configs/bandar.yaml
./bin/bandar serve -config configs/bandar.yaml
curl -fsS http://127.0.0.1:8080/healthz
```

The example routes Ubuntu, Ubuntu security, and Debian repositories. Change
the APT URI to Bandar while preserving your original suites, components,
architectures and trust settings. For example, on a machine that reaches
Bandar through localhost:

```text
deb [signed-by=/usr/share/keyrings/ubuntu-archive-keyring.gpg] http://127.0.0.1:8080/repositories/ubuntu resolute main universe
```

A Debian Deb822 example:

```text
Types: deb
URIs: http://127.0.0.1:8080/repositories/debian
Suites: trixie
Components: main
Signed-By: /usr/share/keyrings/debian-archive-keyring.gpg
```

Run `sudo apt-get update` after changing the relevant source. Signature and
package checking stay enabled in APT.

## Configuration and deployment

[Example YAML](configs/bandar.yaml) uses defaults for a local service.
Unknown YAML fields and invalid limits are rejected. Defaults apply first,
YAML overrides them, and `BANDAR_LISTEN` and `BANDAR_DATA` override their
matching settings. File paths are relative to the process working directory.

| Setting | Meaning |
| --- | --- |
| `listen`, `data` | HTTP address and private data directory |
| `max_artifact_bytes`, `max_storage_bytes` | Per-download and aggregate blob/staging byte limits |
| `downloads`, `transfer_timeout` | Concurrent fills and deadline for a shared fill |
| `negative_ttl` | Maximum cache freshness of a 404, defaulting to 30 seconds |
| `gc_interval`, `retention` | Sweep cadence and retention past cache expiration, defaulting to one hour and 30 days |
| `repositories[].metadata_ttl` | Maximum index and Release HTTP freshness |
| `repositories[].allow_private` | Explicit opt-in for private-network origins |
| `repositories[].keyring` | Optional binary OpenPGP archive keyring used by `gpgv` |
| `repositories[].require_valid_until` | Reject Release documents that omit Valid-Until |

```sh
docker compose up --build -d
docker compose logs bandar
curl -fsS http://127.0.0.1:8080/readyz
```

The image runs as UID/GID 65532 and includes CA certificates and `gpgv`.
Compose uses a named data volume and publishes the port on loopback. For a
bind mount, give UID 65532 write access to the private directory before
starting the container. Mount any keyrings read-only and use their container paths.

## Cache and trust

Bandar serves configured public repositories to clients on a trusted network.
Use a TLS-terminating reverse proxy and network or client access controls if
exposing it beyond that boundary. It accepts fixed origins, verifies upstream
HTTPS certificates, checks actual dial addresses, and rejects cross-origin
redirects and client-controlled origin URLs. Private or authenticated artifact
sharing is outside the deployment model. Keep the data directory and its parents
under operator control and use a local filesystem with hard links and file sync.

Bandar preserves signed bytes and verifies by-hash payloads. In transparent
mode APT authenticates the archive and verifies indexes and packages. With a
keyring, Bandar additionally verifies InRelease and detached Release signatures
and checks supported canonical indexes against the authenticated SHA-256 or
SHA-512 record and size. A local SHA-256 blob ID does not imply upstream
authentication. Pool downloads rely on APT for signed package-checksum validation.

Fresh cached objects are available offline. Stale objects require successful
revalidation, and 304 responses never extend signed expiry. For mirrors without
by-hash, distinct requests for Release and mutable indexes can cross a mirror
update. APT retains the final consistency check across those requests.

The blob limit accounts for published files and active write reservations.
SQLite files and small metadata verification buffers are separate. A single
process owns a data directory. Startup and idle sweeps reclaim unreferenced
content. Sustained traffic can defer GC, and storage saturation fails new fills
until resources are available. See [current limitations](docs/development/STATUS.md).

## Development

```sh
make check
make integration
make e2e
make benchmark
```

The opt-in end-to-end test uses `apt-get`, `gpgv`, and a local signed fixture.
No test requires an internet-facing repository. See the [roadmap](docs/development/ROADMAP.md)
for release criteria and future protocol work. Metrics are exposed at
`/metrics` with aggregate counters and a blob/staging usage gauge.

Licensed under [Apache-2.0](LICENSE).
