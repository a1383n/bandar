# Bandar (بندر)

[![CI](https://github.com/a1383n/bandar/actions/workflows/ci.yml/badge.svg?branch=dev)](https://github.com/a1383n/bandar/actions/workflows/ci.yml)
[![Go](https://img.shields.io/badge/Go-1.26.12-00ADD8?logo=go&logoColor=white)](go.mod)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

**Bandar is a lightweight, self-hosted cache for Debian, Ubuntu and Alpine Linux packages.**
When several machines install the same package, Bandar downloads it on demand
and serves subsequent requests from local storage while the entry is fresh.
Preview support includes public Docker pulls and
[npm and Composer 2 registries](docs/registries.md).

[Quick start](#quick-start) · [APT clients](#configure-apt-clients) · [Docker pulls](#docker-pull-through-proxy-preview) · [Configuration](#configuration) · [Troubleshooting](#troubleshooting) · [Contributing](#contributing)

- **Shared downloads** let concurrent clients reuse one upstream fetch.
- **Bounded storage** combines a local SHA-256 blob store, a SQLite index and automatic garbage collection.
- **APT compatibility** preserves signed metadata and supports optional server-side verification with `gpgv`.

Bandar runs as a single Go binary on Linux. It caches requested content, so
a new installation needs upstream access. See the [architecture](docs/architecture/overview.md)
and [current limitations](docs/development/STATUS.md) before deploying.

## Quick start

Use a POSIX shell with Git, Docker Compose v2 with `--wait` support, and curl.
This builds the development branch locally and starts Bandar on loopback.

```sh
git clone --branch dev https://github.com/a1383n/bandar.git
cd bandar
BANDAR_IMAGE=bandar:local docker compose up --build --wait
```

Open [the service page](http://127.0.0.1:8088/) to see the running version.
To test the entire path through the proxy, fetch Debian metadata twice.

```sh
url=http://127.0.0.1:8088/repositories/debian/dists/stable/InRelease
curl -fsS "$url" -o /dev/null
curl -fsS "$url" -o /dev/null
docker compose logs --tail 10 bandar
```

On an empty cache, look for two HTTP 200 records with `"cache_result":"miss"`
followed by `"cache_result":"hit"`. The second request used the local copy.

<details>
<summary>Use a published container image</summary>

From the checkout, run `docker compose up --wait` to use the default
`ghcr.io/a1383n/bandar:dev` image. For a reproducible deployment, set
`BANDAR_IMAGE` to an available versioned image from
[GitHub Packages](https://github.com/a1383n/bandar/pkgs/container/bandar).
Keep the Compose file and configuration aligned with the selected version.
See the [release guide](docs/development/RELEASES.md).

</details>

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

Merge the repository from [configs/alpine.yaml](configs/alpine.yaml) into
your configuration and restart Bandar. Replace the Alpine mirror prefix in
`/etc/apk/repositories` with `https://bandar.example.org/repositories/alpine`
using your own hostname. Keep the existing branch and components.
Run `apk update` and `apk add jq` with signature verification enabled.
See the [Alpine guide](docs/alpine.md) for Docker builds, cache behavior
and verification with real clients.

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

Use the [registry example](configs/registries.yaml) for a separate instance
or add its repositories to your configuration. Both proxies support path
routing, optional dedicated hosts and an explicit public URL for TLS proxies.
The default Compose configuration remains APT-only.

See the [client and migration guide](docs/registries.md) for npm, Yarn
Classic, pnpm, Bun and Composer 2. Public metadata and package archives
are cached. Search bypasses storage. Publish, login and audit are unsupported.

## Configuration

Compose mounts [configs/bandar.yaml](configs/bandar.yaml) read-only.
The file contains the full default configuration with comments.
Unknown fields and invalid limits are rejected.

| Setting | Default | Purpose |
| --- | --- | --- |
| `BANDAR_BIND` / `BANDAR_PORT` | `127.0.0.1` / `8088` | Compose host interface and port |
| `listen` / `data` | `127.0.0.1:8080` / `./data` | Standalone listener and storage directory |
| `max_artifact_bytes` | 1 GiB | Maximum size of one artifact |
| `max_storage_bytes` | 20 GiB | Blob and staging budget |
| `downloads` / `transfer_timeout` | 8 / 5m | Concurrent downloads and deadline per shared download |
| `negative_ttl` | 30s | Maximum time to cache a 404. Set to zero to disable |
| `gc_interval` / `retention` | 1h / 720h | Cleanup interval and expired entry retention outside storage pressure |
| `metadata_ttl` | 5m, Ubuntu Security 1m | Freshness cap in the sample APT repositories |

The image sets `BANDAR_LISTEN=0.0.0.0:8080` and `BANDAR_DATA=/data`.
These override YAML inside the container. A named volume keeps cached data
across container replacements. Standalone relative paths resolve from the
working directory.

After editing YAML, run `docker compose restart bandar`. For environment
changes, repeat your startup command with the same image selection.
For an isolated beta trial, follow the [pilot guide](docs/development/PILOT.md).
See the [preview guide](docs/development/PROXY_PREVIEW.md) for prefetch,
digest fallback, management and multi-registry routing.

### Logging

Bandar writes logs to stderr. Set `logging.format` to `json` or `text` and
`logging.level` to `debug`, `info`, `warn`, or `error`. The defaults are
`json` and `info`. Compose rotates container logs and forwards both
environment overrides to Bandar.

```sh
BANDAR_IMAGE=bandar:local BANDAR_LOG_FORMAT=text BANDAR_LOG_LEVEL=debug docker compose up --wait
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
configured `keyring`, Bandar additionally verifies InRelease and detached Release signatures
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

## Monitoring

Use `/healthz` and `/readyz` for service probes. A successful probe does
not guarantee upstream connectivity. Scrape `/metrics` for Prometheus
counters and gauges. See the [Grafana and Prometheus setup](monitoring/README.md).

## Troubleshooting

| Symptom | What to check |
| --- | --- |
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
./bin/bandar serve -config configs/bandar.yaml
```

Use port **8080** in the client examples for this standalone configuration.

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
| `make benchmark` | Integration benchmarks with allocation statistics |

The default tests use local fixtures. [Live APT verification](docs/development/LIVE_APT.md)
is opt-in. See the [changelog](CHANGELOG.md) for release history.

## Security

Follow the [security policy](SECURITY.md) to report a vulnerability privately.

## License

Bandar is licensed under the [Apache License 2.0](LICENSE).
