# Bandar (بندر)

## Contents

- **Getting started**
  - [Start Bandar with Docker Compose](#quick-start-with-docker)
  - [Run a published beta image](#published-beta-images)
- **Configuration and operations**
  - [Configure Docker Hub](#docker-pull-through-proxy-preview)
  - [Complete configuration example](#complete-configuration-example)
  - [Deployment settings](#configuration-and-deployment)
    - [Logging](#logging)
    - [Outbound proxy](#outbound-proxy)
  - [Cache and trust](#cache-and-trust)
- **Development**
  - [Build from source](#build-from-source)
  - [Run development checks](#development)

**Your packages. Closer to home.**

Bandar is a Linux-first pull-through proxy for APT and public Docker images.
See the [development build guide](docs/development/PROXY_PREVIEW.md) for local tests, multi-registry routing, cache controls and the dashboard.
It uses Go's HTTP stack, a local SHA-256 blob store, and a SQLite WAL index.
The command wires APT and optional Docker proxy adapters into protocol-independent cache
orchestration. See the [architecture overview](docs/architecture/overview.md).

Open `/` to see the service name, purpose and running binary version. Online means the HTTP server responded. It does not check upstream availability.

## Quick start with Docker

Run these commands in order in a POSIX shell with Docker Compose and `curl`.
They download the current files from `dev` and run the published `dev` image
for Linux amd64.

```sh
mkdir bandar && cd bandar && mkdir configs

curl -fsSL https://raw.githubusercontent.com/a1383n/bandar/dev/configs/bandar.yaml -o configs/bandar.yaml

curl -fsSL https://raw.githubusercontent.com/a1383n/bandar/dev/compose.yaml -o compose.yaml

docker compose up -d
```

If the download URLs return `404` and you have repository access, run these
commands with GitHub CLI from the same directory in place of the two downloads.

```sh
gh auth login

gh api -H 'Accept: application/vnd.github.raw+json' 'repos/a1383n/bandar/contents/configs/bandar.yaml?ref=dev' > configs/bandar.yaml

gh api -H 'Accept: application/vnd.github.raw+json' 'repos/a1383n/bandar/contents/compose.yaml?ref=dev' > compose.yaml
```

Check that Bandar is ready.

```sh
docker compose ps
curl -fsS http://127.0.0.1:8088/readyz
```

Follow the service logs or stop the Compose stack with these commands.

```sh
docker compose logs -f bandar
docker compose down
```

Compose runs Bandar in the background. The service binds to host loopback
on port 8088. To choose
another host port, set `BANDAR_PORT` and use that port in your APT URLs.
For LAN access, set `BANDAR_BIND` to the host interface address and restrict
access at the firewall. The public proxy and metrics endpoints have no client
login.
The image runs as UID/GID 65532 and includes CA certificates and `gpgv`.
The named volume preserves cache data across container replacement. To build
and run from a source checkout, run this from the repository root.

```sh
BANDAR_IMAGE=bandar:local docker compose up --build --wait
```

Compose mounts [configs/bandar.yaml](configs/bandar.yaml) read-only. To apply
YAML edits, run `docker compose restart bandar`. For environment changes,
rerun the startup command to recreate the service as needed.

## Published beta images

After the first successful release workflow, GitHub Packages contains the
Linux amd64 beta image. Use an exact release tag to run a published image:

```sh
docker pull ghcr.io/a1383n/bandar:0.1.0-beta.1
```

See the [release workflow guide](docs/development/RELEASES.md) for release
rules and how to run the image with Compose.

## Docker pull-through proxy (preview)

In [configs/bandar.yaml](configs/bandar.yaml), add this entry under the existing
`repositories:` key alongside the APT entries.

```yaml
  - name: dockerhub
    type: docker
    upstream: https://registry-1.docker.io
```

If Bandar is already running, reload the configuration.

```sh
docker compose restart bandar
```

Use a TLS reverse proxy for remote clients. Anyone with access can pull
public content through the configured origin. The repository name is internal.
One registry can omit `host`. Multiple registries require distinct hostnames.
Client credentials are ignored. Anonymous Bearer tokens are scoped to a
repository and cached in memory. Docker Hub uses auth.docker.io. Other
registries need anonymous access or a same-origin HTTPS Bearer realm. HTTP origins require explicit `allow_private: true`
and should be limited to trusted test networks.

GET and HEAD support Docker schema 2, OCI manifests, image indexes and
SHA-256 blobs. Clients select the platform. Tags revalidate after the configured
TTL. Digest requests have a one-year freshness ceiling. Upstream cache rules
can shorten both. A cold HEAD fetches the complete object. Manifests are
limited to 2 MiB and layers must fit the artifact and transfer limits.
Push, delete, tag listing and private images are unsupported.

## Complete configuration example

The ready-to-use [configs/bandar.yaml](configs/bandar.yaml) is mounted by
Compose and enables direct access to Ubuntu, Ubuntu Security, and Debian.
It is also a starting point for standalone use. Compose sets the container
listener to `0.0.0.0:8080` and data path to `/data` through environment
variables. The host port remains `8088` unless you set `BANDAR_PORT`.

```yaml
# Standalone defaults. Docker Compose overrides both values inside the container.
listen: "127.0.0.1:8080"
data: "./data"

logging:
  format: json                    # json or text
  level: info                     # debug, info, warn, or error
  access: true                    # Enable per-request access logs at info level

proxy:
  url: ""                         # Direct by default. Example: socks5://proxy:1080
  exclude_domains: []             # Exact domains and subdomains, e.g. ["archive.ubuntu.com"]

max_artifact_bytes: 1073741824     # 1 GiB per upstream artifact
max_storage_bytes: 21474836480    # 20 GiB for stored blobs and staging
downloads: 8                     # Maximum concurrent upstream fills
transfer_timeout: 5m             # Deadline for a shared upstream fill
negative_ttl: 30s                # Maximum time to cache an upstream 404 (0 disables)
gc_interval: 1h                  # Interval between garbage collection attempts
retention: 720h                  # Keep expired entries for 30 days outside storage pressure

repositories:
  - name: ubuntu                  # Route: /repositories/ubuntu/
    type: apt
    upstream: https://archive.ubuntu.com/ubuntu
    metadata_ttl: 5m               # Maximum HTTP freshness for Release files and indexes
    allow_private: false          # Enable only for an explicitly trusted private origin
    keyring: ""                   # Optional path to a binary archive keyring for gpgv
    require_valid_until: false    # Require the field when true. Expired metadata is always rejected.
  - name: ubuntu-security
    type: apt
    upstream: https://security.ubuntu.com/ubuntu
    metadata_ttl: 1m
  - name: debian
    type: apt
    upstream: https://deb.debian.org/debian
    metadata_ttl: 5m
```

The first repository shows every repository field. Later entries use the same
defaults for omitted fields. An empty keyring leaves archive authentication to
APT. To enable server-side verification, mount the archive keyring read-only
and set `keyring` to its path inside the container.

To try proxy routing, use an address reachable from Bandar and specify any
domains that should connect directly:

```yaml
proxy:
  url: "http://proxy:3128"  # Or socks5://proxy:1080
  exclude_domains: ["archive.ubuntu.com"]
```

## Configuration and deployment

[Example YAML](configs/bandar.yaml) uses defaults for a local service.
Unknown YAML fields and invalid limits are rejected. Defaults apply first,
YAML overrides them, and `BANDAR_LISTEN` and `BANDAR_DATA` override their
matching settings. File paths are relative to the process working directory.

### Logging

Bandar writes logs to stderr. Set `logging.format` to `json` or `text` and
`logging.level` to `debug`, `info`, `warn`, or `error`. The defaults are
`json` and `info`. Compose rotates container logs and forwards both
environment overrides to Bandar.

```sh
BANDAR_LOG_FORMAT=text BANDAR_LOG_LEVEL=debug docker compose up --wait
docker compose logs -f bandar
```

Set `logging.access: true` to log HTTP status, duration in milliseconds,
and cache lookup result at info level. A stale or missing cache entry logs
`miss`, a fresh entry logs `hit`, and uncached proxying logs `bypass`.
Explicit outage fallback logs `stale`. Requests without a cache decision log `none`. Health and metrics endpoints
are excluded. Access records omit URLs, client addresses, and headers.

### Outbound proxy

Configure one outbound proxy for Bandar's upstream requests. Leave the URL
unset for direct connections.

Supported URL schemes are `http`, `https`, `socks5`, and `socks5h`. For an
HTTP proxy, use a URL such as `http://127.0.0.1:3128`. Optional proxy
credentials may be supplied in the URL. Use `BANDAR_PROXY_URL` to override
the YAML URL and `BANDAR_PROXY_EXCLUDE_DOMAINS` for a comma-separated override.
An empty environment override clears its corresponding setting.

Each exclusion matches the named domain and its subdomains, ignoring case and
an optional leading dot or `*.`. For example, `example.org` matches
`mirror.example.org`. Excluded hosts connect directly under Bandar's normal
address policy. Proxied hosts still need a permitted local DNS result when
`allow_private` is disabled. Use a trusted proxy that enforces the same
destination policy at its end because it resolves the origin independently.
Origin TLS verification and redirect restrictions apply to both routes.

For a bind mount, give UID 65532 write access to the private data directory.
Mount keyrings read-only and use their container paths. From inside the
container, localhost refers to Bandar itself. Use a reachable proxy host
or a Compose service name for an external proxy.

## Cache and trust

Bandar serves configured public repositories to clients on a trusted network.
Use a TLS-terminating reverse proxy and network or client access controls if
exposing it beyond that boundary. It accepts fixed origins, verifies upstream
HTTPS certificates, checks actual dial addresses, and rejects client-controlled
origin URLs. Cross-origin redirects are blocked except for selected HTTPS
Docker Hub blob delivery hosts. Private or authenticated artifact
sharing is outside the deployment model. Keep the data directory and its parents
under operator control and use a local filesystem with hard links and file sync.

Bandar preserves signed bytes and verifies by-hash payloads. In transparent
mode APT authenticates the archive and verifies indexes and packages. With a
keyring, Bandar additionally verifies InRelease and detached Release signatures
and checks supported canonical indexes against the authenticated SHA-256 or
SHA-512 record and size. A local SHA-256 blob ID does not imply upstream
authentication. Pool downloads rely on APT for signed package-checksum validation.

Fresh cached objects are available offline. Stale objects require successful
revalidation unless optional digest-only fallback applies. HTTP 304 responses
never extend signed expiry. For mirrors without
by-hash, distinct requests for Release and mutable indexes can cross a mirror
update. APT retains the final consistency check across those requests.

The blob limit accounts for published files and active write reservations.
SQLite files and small metadata verification buffers are separate. A single
process owns a data directory. Startup and idle sweeps reclaim unreferenced
content. Sustained traffic can defer GC, and storage saturation fails new fills
until resources are available. See [current limitations](docs/development/STATUS.md).

## Build from source

With Go 1.26.12 installed, run `make build` then
`./bin/bandar serve -config configs/bandar.yaml`. The source configuration
listens on port 8080. Install `gpgv` when using server-side verification.

## Development

```sh
make check
make integration
make e2e
make benchmark
```

The opt-in end-to-end test uses `apt-get`, `gpgv`, and a local signed fixture.
The default test suite uses local fixtures. See [live APT verification](docs/development/LIVE_APT.md) for the opt-in Ubuntu and Debian check. See the [roadmap](docs/development/ROADMAP.md)
for release criteria and future protocol work. Metrics are exposed at
`/metrics` with HTTP, cache, repository, upstream, storage and process metrics.
See [Grafana dashboard and Prometheus setup](monitoring/README.md).

Licensed under [Apache-2.0](LICENSE).
