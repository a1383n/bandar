# Bandar (بندر)

[![CI](https://github.com/a1383n/bandar/actions/workflows/ci.yml/badge.svg?branch=dev)](https://github.com/a1383n/bandar/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/Go-1.26.12-00ADD8?logo=go&logoColor=white)](go.mod)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

**One shared cache for packages, container images and application dependencies.**

Bandar is a self-hosted repository proxy for **APT, Alpine apk, Docker/OCI,
npm and Composer 2**. Your developers and CI runners keep using their usual
tools. When several clients request the same public artifact, Bandar can
share one upstream download and serve fresh copies from local storage.

[Documentation](docs/README.md) · [Quick start](#quick-start) · [Client setup](#supported-repositories) · [Configuration](#configuration) · [Performance](docs/performance.md) · [Architecture](docs/architecture/overview.md) · [Troubleshooting](#troubleshooting)

## Supported repositories

| Repository | Client | Example route | Guide |
| --- | --- | --- | --- |
| APT | apt, apt-get | `/repositories/debian/` | [Debian and Ubuntu](#configure-apt-clients) |
| Alpine | apk | `/repositories/alpine/` | [Indexes and packages](docs/alpine.md) |
| Docker / OCI | Docker Engine | `/v2/` | [Pulls and routing](#docker-pull-through-proxy-preview) |
| npm | npm, Yarn Classic, pnpm, Bun | `/repositories/npm/` | [Registry and lockfiles](docs/registries.md) |
| Composer | Composer 2 | `/repositories/composer/` | [Metadata and archives](docs/registries.md) |

The [starter configuration](bandar.example.yaml) runs all five types in
one process, each with its own upstream policy. Alpine, Docker/OCI, npm
and Composer 2 are in preview. The service supports public reads. Publishing,
private registries and arbitrary URL forwarding are outside its scope.

## What changes on a repeat build?

- **Cold cache.** The first request needs upstream access. Concurrent
  requests for the same object can share one download. Distinct downloads
  wait in a bounded queue when all eligible download slots are in use.
- **Warm cache.** Fresh files are served locally. Identical bytes can share
  disk space even when repository entries have different expiry times.
- **Expired entry.** A revalidation can still contact the origin. A warm
  cache alone cannot guarantee an offline build.

One Linux binary uses SQLite and a local SHA-256 blob store. Measure
[upstream bytes, latency and saturation](docs/performance.md) before
tuning concurrency. Review [deployment limits](docs/development/STATUS.md)
before moving shared runners.

## Quick start

Save this as `compose.yaml` and run `docker compose up -d --wait` with
Docker Compose v2.23.1 or later. Open [Bandar](http://127.0.0.1:8088/).

```yaml
services:
  bandar:
    image: ghcr.io/a1383n/bandar:0.1.0-beta.3
    ports:
      - "${BANDAR_BIND:-127.0.0.1}:${BANDAR_PORT:-8088}:8080"
    environment:
      - BANDAR_PROXY_URL
      - BANDAR_PROXY_EXCLUDE_DOMAINS
      - BANDAR_LOG_FORMAT
      - BANDAR_LOG_LEVEL
    volumes:
      - bandar-data:/data
    configs:
      - source: bandar
        target: /etc/bandar.yaml
    restart: unless-stopped
    stop_grace_period: 20s

volumes:
  bandar-data:

configs:
  bandar:
    content: |
      repositories:
        - name: debian
          type: apt
          upstream: https://deb.debian.org/debian
          metadata_ttl: 5m
        - name: ubuntu
          type: apt
          upstream: https://archive.ubuntu.com/ubuntu
          metadata_ttl: 5m
        - name: ubuntu-security
          type: apt
          upstream: https://security.ubuntu.com/ubuntu
          metadata_ttl: 1m
        - name: alpine
          type: alpine
          upstream: https://dl-cdn.alpinelinux.org/alpine
          metadata_ttl: 5m
        - name: npm
          type: npm
          upstream: https://registry.npmjs.org
          metadata_ttl: 5m
        - name: composer
          type: composer
          upstream: https://repo.packagist.org
          metadata_ttl: 5m
        - name: dockerhub
          type: docker
          upstream: https://registry-1.docker.io
          metadata_ttl: 5m
```

### Add a repository

Append an entry under `repositories:` in `compose.yaml`, matching the indentation
of the other entries.
For example, add another public npm registry under your own route.

```yaml
  - name: team-npm
    type: npm
    upstream: https://registry.npmjs.org
```

Choose a unique name of up to 63 lowercase letters, digits and hyphens.
Start with a letter or digit. Set `type` to `apt`, `alpine`, `npm`, `composer`
or `docker` and use the matching upstream URL. Keep credentials out of URLs.
Docker uses `/v2/` and needs distinct hostnames for multiple registries.

Validate the edited file before replacing the running container. The named
volume keeps the cache. Test the new route with your usual client.

```sh
docker compose run --rm --no-deps bandar config validate -config /etc/bandar.yaml &&
docker compose up -d --force-recreate --wait
npm view is-number version --registry=http://127.0.0.1:8088/repositories/team-npm/
```

### Production deployment

Follow the [Linux deployment guide](docs/production.md) for a pinned
Beta 3 image, local build from the release tag, TLS, backups and rollback.
Use the same Compose file and `bandar.yaml` throughout. The current service
is a beta. Test your real workloads before expanding access.

**Migrating an existing install?** Before updating the checkout, back up
the active YAML outside the repository. Copy it to `./bandar.yaml` instead
of copying the example. Preserve your Compose project name and data volume.
The previous local overlay used project `bandar-local`. Keep that project
with `docker compose -p bandar-local` for every command in that deployment.

## Configure APT clients

Back up the active source file in `/etc/apt/sources.list` or
`/etc/apt/sources.list.d/`. Replace only the matching archive URL in
`URIs:` or the legacy `deb` line. Keep the existing suites, components,
architectures and signing keys. Leave unmatched sources unchanged.

| Archive | Replacement URL on the Compose host |
| --- | --- |
| `archive.ubuntu.com/ubuntu` | `http://127.0.0.1:8088/repositories/ubuntu/` |
| `security.ubuntu.com/ubuntu` | `http://127.0.0.1:8088/repositories/ubuntu-security/` |
| `deb.debian.org/debian` | `http://127.0.0.1:8088/repositories/debian/` |

For example, a Debian Bookworm entry in a `.sources` file might look like this.

```text
Types: deb
URIs: http://127.0.0.1:8088/repositories/debian/
Suites: bookworm bookworm-updates
Components: main
Signed-By: /usr/share/keyrings/debian-archive-keyring.gpg
```

The sample configuration has no Debian Security route. Keep that source
pointing to its original archive. Run `sudo apt-get update` and check for
the Bandar URL in the output. To revert, restore the backup and rerun the update.

> **Network access**
> Loopback works only on the host running Bandar. For other machines, use
> a reachable HTTPS endpoint behind a reverse proxy and restrict client access.
> The proxy and metrics endpoints have no built-in client login.

## Alpine Linux (preview)

The starter file includes Alpine. For other configurations, copy the entry
from [bandar.example.yaml](bandar.example.yaml). Replace the Alpine mirror prefix in
`/etc/apk/repositories` with `https://bandar.example.org/repositories/alpine`
using your own hostname. Keep the existing branch and components.
Run `apk update` and `apk add jq` with signature verification enabled.
See the [Alpine guide](docs/alpine.md) for Docker builds, cache behavior
and verification with real clients.

## Docker pull-through proxy (preview)

The starter file already contains this entry. For other configurations,
add it under the existing `repositories:` key.

```yaml
  - name: dockerhub
    type: docker
    upstream: https://registry-1.docker.io
```

After [applying configuration changes](#add-a-repository), test a pull.

```sh
docker pull 127.0.0.1:8088/library/alpine:latest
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

## npm and Composer 2 proxies (preview)

Use the [registry example](bandar.example.yaml) for a separate instance
or add its repositories to your configuration. Both proxies support path
routing, optional dedicated hosts and an explicit public URL for TLS proxies.

See the [client and migration guide](docs/registries.md) for npm, Yarn
Classic, pnpm, Bun and Composer 2. Public metadata and package archives
are cached. Search bypasses storage. Publish, login and audit are unsupported.

## Configuration

See the [full configuration reference](docs/configuration.md) for all YAML
settings, environment variables, defaults and [host and path routing](docs/configuration.md#repository-routing).
Build from this checkout to use custom paths or APT and Alpine hostnames.
The Beta 3 image in the quick start predates these settings.

The quick start embeds the configuration in `compose.yaml`. The repository’s
[Compose file](compose.yaml) mounts `./bandar.yaml` read-only. A missing file stops startup.
The [template](bandar.example.yaml) documents the available limits.
Unknown fields and invalid limits are rejected.

| Setting | Default | Purpose |
| --- | --- | --- |
| `BANDAR_BIND` / `BANDAR_PORT` | `127.0.0.1` / `8088` | Compose host interface and port |
| `listen` / `data` | `127.0.0.1:8080` / `./data` | Standalone listener and storage directory |
| `max_artifact_bytes` | 1 GiB | Maximum size of one artifact |
| `max_storage_bytes` | 20 GiB | Blob and staging budget |
| `downloads` / `transfer_timeout` | 32 / 5m | Concurrent downloads and deadline per shared download |
| `repositories[].downloads` | 16 | Per repository, capped by global `downloads` |
| `queue_size` / `queue_timeout` | 256 / 10s | Waiting jobs and maximum wait per [queue](docs/configuration.md) |
| `negative_ttl` | 30s | Maximum time to cache a 404. Set to zero to disable |
| `gc_interval` / `retention` | 1h / 720h | Cleanup interval and expired entry retention outside storage pressure |
| `metadata_ttl` | 1m | Metadata freshness cap. The quick start sets 5m except for Ubuntu Security. |

The image sets `BANDAR_LISTEN=0.0.0.0:8080` and `BANDAR_DATA=/data`.
These override YAML inside the container. A named volume keeps cached data
across container replacements. Standalone relative paths resolve from the
working directory.

After editing YAML, [validate and recreate the service](#add-a-repository)
using the same Compose file and image selection.
For an isolated beta trial, follow the [pilot guide](docs/development/PILOT.md).
See the [preview guide](docs/development/PROXY_PREVIEW.md) for prefetch,
digest fallback, management and multi-registry routing.

### Logging

Bandar writes logs to stderr. Set `logging.format` to `json` or `text` and
`logging.level` to `debug`, `info`, `warn`, or `error`. The defaults are
`json` and `info`. Both Compose examples forward the log format and level.
The repository’s Compose file also configures log rotation.

```sh
BANDAR_LOG_FORMAT=text BANDAR_LOG_LEVEL=debug docker compose up --wait
docker compose logs -f bandar
```

Access logging is enabled by default on `dev`. Set `logging.access: false`
to disable it. Beta 5 and earlier require an explicit opt-in and log fewer
fields. Both JSON and text include the same request details at info level.

```text
time=2026-12-25T12:00:00Z level=INFO msg="HTTP access" method=GET host=mirror.example.org path=/docker/dists/noble/InRelease repository=docker-ubuntu status=200 duration_ms=12.45 cache_result=hit
```

The path is the escaped public request path. It can reveal package names
and versions. Keep credentials out of paths and restrict access to logs.
The repository field is empty when no repository was selected. Query
strings, client addresses, cookies and authorization headers are excluded.
Health, readiness and metrics requests produce no access record.

A stale or missing cache entry logs `miss`, a fresh entry logs `hit`, and
uncached proxying logs `bypass`. Explicit outage fallback logs `stale`.
Requests without a cache decision log `none`.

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
origin URLs. Protocol adapters constrain cross-origin downloads. Docker blob redirects
and registry archive links have separate destination rules. See the
[registry policy](docs/adr/0006-registry-links.md). Private or authenticated artifact
sharing is outside the deployment model. Keep the data directory and its parents
under operator control and use a local filesystem with hard links and file sync.

Bandar preserves signed bytes and verifies by-hash payloads. In transparent
mode APT authenticates the archive and verifies indexes and packages. With a
configured `keyring`, Bandar additionally verifies InRelease and detached Release signatures
and checks supported canonical indexes against the authenticated SHA-256 or
SHA-512 record and size. A local SHA-256 blob ID does not imply upstream
authentication. Pool downloads rely on APT for signed package-checksum validation.

Fresh cached objects are available offline. Eligible expired responses have a
[30-day default outage window](docs/configuration.md#offline-use). HTTP 304 responses
never extend signed expiry. For mirrors without
by-hash, distinct requests for Release and mutable indexes can cross a mirror
update. APT retains the final consistency check across those requests.

The blob limit accounts for published files and active write reservations.
SQLite files and small metadata verification buffers are separate. A single
process owns a data directory. Startup and idle sweeps reclaim unreferenced
content. Sustained traffic can defer GC, and storage saturation fails new fills
until resources are available. See [current limitations](docs/development/STATUS.md).

## Monitoring

Use `/healthz` and `/readyz` for service probes. A successful probe does
not guarantee upstream connectivity. Scrape `/metrics` for Prometheus
counters and gauges. See the [Grafana and Prometheus setup](monitoring/README.md).

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| Docker reports a mount error for `bandar.yaml` | Create the file before starting Compose. Docker Desktop can leave an empty directory with that name after a failed start. Rename that directory, then copy `bandar.example.yaml` to `bandar.yaml`. |
| Port 8088 is busy | Prefix the startup command with `BANDAR_PORT=8089` and update client URLs. |
| APT gets a 404 | Match the repository name and suite to the configured upstream. Check for a duplicated `/ubuntu` or `/debian` suffix. |
| APT reports a signature or expiry error | Check the system clock, archive keyring and upstream metadata. Keep signature and expiry checks enabled. |
| Downloads fail after the cache fills | Check free space, write permissions, artifact size and the storage budget. Inspect service logs for the failing limit. |
| A container cannot reach an outbound proxy | Use a hostname reachable from the container. Loopback inside the container refers to Bandar itself. |

## Build from source

On Linux with GNU Make and Go 1.26.12, run the following from the repository root.
Install `gpgv` for server-side APT verification.

```sh
make build
./bin/bandar serve
```

The standalone binary reads `bandar.yaml` from the working directory.
Use the [starter file](bandar.example.yaml) and port **8080** for standalone clients.

## Contributing

For setup questions, see [support](SUPPORT.md). To [report a bug or propose a feature](https://github.com/a1383n/bandar/issues/new/choose),
include a short example with private details removed.

Read the [contribution guide](CONTRIBUTING.md), [code of conduct](CODE_OF_CONDUCT.md)
and [roadmap](docs/development/ROADMAP.md).
Run the checks relevant to your change.

| Command | Coverage |
| --- | --- |
| `make check` | Formatting, vet, tests and race detection |
| `make integration` | Integration tests without Go test caching |
| `make e2e` | Local signed APT fixture with `apt-get` and `gpgv` |
| `make benchmark` | Local cache and registry benchmarks with allocation statistics |
| `make stress` | Concurrent cold, warm and distinct requests with admission checks |

The default tests use local fixtures. [Live APT verification](docs/development/LIVE_APT.md)
is opt-in. See the [changelog](CHANGELOG.md) for release history.

## Security

[Report a vulnerability privately](https://github.com/a1383n/bandar/security/advisories/new).
Read the [security policy](SECURITY.md) for reporting and redaction guidance.

## License

Bandar is licensed under the [Apache License 2.0](LICENSE).
