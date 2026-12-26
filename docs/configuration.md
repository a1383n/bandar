# Bandar configuration reference

In the [Compose quick start](../README.md#quick-start), edit the YAML inside
`configs.bandar.content`. Keep the indentation under `content: |`. In a
source checkout, copy [bandar.example.yaml](../bandar.example.yaml) to
`bandar.yaml` and edit that file. The repository’s [compose.yaml](../compose.yaml)
mounts it read-only at `/etc/bandar.yaml`.

Use one YAML document in a regular file up to 1 MiB. Bandar rejects unknown
fields. Durations use units such as `30s`, `5m` and `24h`. Sizes are integer
bytes. Defaults below apply when fields are omitted, before environment overrides.

## Server and cache

| YAML field | Default | Meaning and limits |
| --- | --- | --- |
| `listen` | `127.0.0.1:8080` | Listener address with a numeric port |
| `data` | `./data` | SQLite and blob directory, relative to the working directory if unspecified |
| `max_artifact_bytes` | `1073741824` (1 GiB) | Per artifact, at least 1 byte and less than 1 PiB |
| `max_storage_bytes` | `21474836480` (20 GiB) | Blob and staging budget, at least `max_artifact_bytes` |
| `downloads` | `32` | 1–128 concurrent downloads across repositories |
| `queue_size` | `256` | 0–4096 waiting jobs per queue. Zero disables waiting |
| `queue_timeout` | `10s` | Maximum wait per queue, above zero and at most 1m |
| `transfer_timeout` | `5m` | Time per shared download, above zero and at most 24h |
| `negative_ttl` | `30s` | Cache 404 responses for up to 1h. Set to `0s` to disable |
| `offline_grace` | `720h` | Global outage window after expiry, 0 to 8760h. See [offline use](#offline-use) |
| `offline_only` | `false` | Skip all upstream requests, including refresh, prefetch and search |
| `gc_interval` | `1h` | Time between cleanup runs, at least 1s |
| `retention` | `720h` | Expired entry retention outside storage pressure, at least 1s |
| `repositories` | Required | List of 1–256 repository mappings |

Misses, revalidations and bypass requests share a download queue. Requests
for the same cache key share one fill. The oldest job with available
repository capacity runs next. The transfer timeout starts after admission.
Composer and npm share a separate queue for metadata rendering, including
warm hits, with four active responses. Both queues use the same size and
timeout settings. A full queue or expired wait returns HTTP 503 with
`Retry-After: 1`. Higher concurrency increases memory and staging demand.

## Offline use

Keep `offline_only: false` for automatic recovery. Expiry triggers normal
revalidation. If DNS or the connection fails, or the upstream returns 500,
502, 503 or 504, Bandar can use the previous eligible response. Automatic
mode waits for network failure and tries again on the next expired request.
It marks fallback with `Cache-Status: Bandar; fwd=stale` and
`Cache-Control: no-store`. This never resets freshness.

1. With connectivity, run a clean install through Bandar for every target
   platform, including dependencies and image layers. Preloading metadata
   alone leaves missing files. Older mutable entries need a full online
   response to establish offline eligibility after upgrade.
2. Set `offline_only: true` at the YAML root and restart. Repeat with an empty
   client cache, unchanged repository identity and the same lockfiles. Check
   hit and stale access records. Missing objects and search fail locally.
3. Restore `offline_only: false` and restart to resume updates. Set
   `offline_grace: 0s` and keep all `stale_if_error` values zero to require
   fresh responses. Signed validity deadlines always take precedence.

Fallback requires previously stored successful bytes and permission to reuse
them. A 404, access denial, rate limit, certificate error or integrity failure
does not trigger fallback. Responses requiring revalidation via no-cache,
must-revalidate, proxy-revalidate or s-maxage are excluded. Mutable tags
and package lists can miss security updates during an outage.

By default the base window lasts 30 days after expiry. Complete HTTP 200
artifact GETs count per repository key and content digest. At five downloads
the deadline extends to at least twice the grace period after the last
download, and at twenty to three times. The absolute limit is three grace
periods after expiry. HEAD, partial transfers and metadata do not add credit.
The thresholds are fixed. A replacement digest starts over.

The hourly sweep honors these windows even at 90% storage use, when ordinary
retention is waived. New fills can fail if protected content fills the budget.
After a crash up to 128 recent download credits may be lost. Orderly shutdown
and GC flush pending counts. See [ADR 0009](adr/0009-offline-cache.md).

## Logging and outbound proxy

Dots indicate nested YAML fields. See the [example](#example-configuration) below.

| YAML field | Default | Meaning and limits |
| --- | --- | --- |
| `logging.format` | `json` | `json` or `text` |
| `logging.level` | `info` | `debug`, `info`, `warn` or `error` |
| `logging.access` | `true` | Emit [access records](../README.md#logging) including host and path at info level. Set to `false` to disable. Beta 5 and earlier default to `false` |
| `proxy.url` | `""` | Direct by default. Accepts `http`, `https`, `socks5` and `socks5h` |
| `proxy.exclude_domains` | `[]` | Bypass the proxy for these domains and their subdomains |

Keep proxy credentials out of tracked files. Review [proxy routing and DNS](../README.md#outbound-proxy)
before enabling a proxy.

## Repository fields

Each item in `repositories` defines one upstream. Keep credentials, queries
and fragments out of upstream URLs. Use HTTPS. APT also accepts HTTP.
Other adapters require HTTPS unless `allow_private` is enabled.

| Field | Default | Meaning and limits |
| --- | --- | --- |
| `name` | Required | Unique, 1–63 lowercase letters, digits or hyphens. Start with a letter or digit |
| `type` | Required | `apt`, `alpine`, `docker`, `npm` or `composer` |
| `downloads` | `16` | Per repository, capped by global `downloads`. Use 1–128 or zero for the default |
| `upstream` | Required | Origin base URL. Docker/OCI requires the registry root |
| `max_metadata_bytes` | `67108864` | npm only. Zero selects 64 MiB. Maximum 128 MiB. Changing the effective limit selects a separate cache namespace. |
| `metadata_ttl` | `1m` | Base freshness cap up to 24h. Zero selects the default |
| `metadata_max_ttl` | `0s` | npm only. Enable [adaptive freshness](registries.md#npm-metadata-traffic) by choosing a ceiling from metadata_ttl to 24h. Omission or zero keeps the fixed cap |
| `allow_private` | `false` | Permit private upstream addresses only for explicitly trusted origins |
| `host` | `""` | Optional DNS hostname without a port. Use distinct hosts for multiple Docker registries |
| `path` | `""` | Optional public prefix for APT, Alpine, npm and Composer. See [routing](#repository-routing) |
| `public_url` | `""` | Client-facing npm or Composer archive base URL. Include the repository path. When omitted, Bandar derives links from a trusted request host |
| `keyring` | `""` | APT only. Path to a binary OpenPGP keyring up to 2 MiB for server verification with `gpgv`. Mount it read-only inside the container |
| `require_valid_until` | `false` | APT only. Require signed metadata to include `Valid-Until`. Expired metadata is rejected either way |
| `stale_if_error` | `0s` | Legacy digest-only allowance up to 24h. The larger of this and the global grace applies for verified immutable entries. Alpine rejects nonzero values |
| `prefetch` | `[]` | Up to 32 cacheable paths relative to the repository root, without a leading slash, query or fragment |
| `refresh_interval` | `0s` | At least 1m with prefetch targets. Omit or set to zero otherwise |

See [registry URLs](registries.md) and [prefetch and fallback rules](development/PROXY_PREVIEW.md).
Prefetching an index does not download the packages it lists.

## Environment variables

Bandar applies environment overrides after reading YAML. The image sets
`BANDAR_LISTEN` and `BANDAR_DATA`. Both Compose examples forward the four
proxy and logging variables. Add any other required variables explicitly
to the service environment.

| Variable | Effect |
| --- | --- |
| `BANDAR_LISTEN` | Overrides `listen`. Image default is `0.0.0.0:8080` |
| `BANDAR_DATA` | Overrides `data`. Image default is `/data` |
| `BANDAR_PROXY_URL` | Overrides `proxy.url`. Empty selects direct connections |
| `BANDAR_PROXY_EXCLUDE_DOMAINS` | Comma-separated replacement for `proxy.exclude_domains`. Empty clears the list |
| `BANDAR_LOG_FORMAT` | Overrides `logging.format` |
| `BANDAR_LOG_LEVEL` | Overrides `logging.level` |
| `BANDAR_ADMIN_TOKEN` | Enables [management](development/PROXY_PREVIEW.md#management) with a random secret of at least 32 bytes. Disabled when empty. Only loopback peers inside the server’s network namespace can connect |

Compose reads the following variables on the host.

| Variable | Default | Effect |
| --- | --- | --- |
| `BANDAR_BIND` | `127.0.0.1` | Host interface for the published port |
| `BANDAR_PORT` | `8088` | Published port |
| `BANDAR_IMAGE` | `bandar:local` | Image in the repository’s Compose file. The quick start sets its image directly |

## Example configuration

This standalone `bandar.yaml` enables access logging and refreshes Debian
metadata every 15 minutes. To use it in the quick start, replace the entire
indented YAML block under `content: |` and preserve its indentation.

```yaml
listen: "127.0.0.1:8080"
data: ./data
logging:
  format: json
  level: info
  access: true
proxy:
  url: ""
  exclude_domains: []
max_artifact_bytes: 1073741824
max_storage_bytes: 21474836480
downloads: 32
queue_size: 256
queue_timeout: 10s
transfer_timeout: 5m
negative_ttl: 30s
gc_interval: 1h
retention: 720h
repositories:
  - name: debian
    type: apt
    upstream: https://deb.debian.org/debian
    metadata_ttl: 5m
    allow_private: false
    keyring: ""
    require_valid_until: false
    prefetch: [dists/stable/InRelease]
    refresh_interval: 15m
  - name: alpine
    type: alpine
    upstream: https://dl-cdn.alpinelinux.org/alpine
  - name: dockerhub
    type: docker
    upstream: https://registry-1.docker.io
    host: ""
    stale_if_error: 1h
  - name: npm
    type: npm
    upstream: https://registry.npmjs.org
    public_url: ""
  - name: composer
    type: composer
    downloads: 16
    upstream: https://repo.packagist.org
```

## Repository routing

**Version:** Custom paths and APT or Alpine host matching require a build
from this revision. The quick start pins Beta 3, which rejects these fields.
From a checkout, save the following as `bandar.yaml` and use the repository’s
Compose file with `docker compose up -d --build --wait`.

Forward the original Host and path from Traefik or Nginx. One hostname rule
for `mirror.example.org` serves both archives without prefix rewriting.

```yaml
repositories:
  - name: alpine
    type: alpine
    host: mirror.example.org
    path: /alpine
    upstream: https://dl-cdn.alpinelinux.org/alpine
  - name: docker-ubuntu
    type: apt
    host: mirror.example.org
    path: /docker
    upstream: https://download.docker.com/linux/ubuntu
```

For example, clients can fetch Alpine indexes under
`https://mirror.example.org/alpine/edge/main/` and Ubuntu packages for
Docker Engine under `https://mirror.example.org/docker/`. Follow
[Docker’s Ubuntu APT setup](https://docs.docker.com/engine/install/ubuntu/)
to obtain the signing key directly from Docker. Change only the repository
URI and keep the client’s signature checks enabled.

| APT or Alpine settings | Route for repository `linux` |
| --- | --- |
| Neither | Any host at `/repositories/linux/` |
| `host: mirror.example.org` | Only `mirror.example.org/repositories/linux/` |
| `path: /linux` | Any host at `/linux/` |
| Both | Only `mirror.example.org/linux/` |
| `host: linux.example.org` and `path: /` | Repository paths directly under `linux.example.org/` |

- Hosts match case-insensitively and ignore the request port. The Host
  header selects a route. Use network controls for access restrictions.
- Paths are case-sensitive and match complete segments. A trailing slash
  in configuration is optional. Use letters, digits, dots, underscores,
  hyphens and tildes in segments. Empty segments, `.` and `..` are invalid.
- An explicit path replaces the default route. Prefixes such as `/linux`
  and `/linux/debian` overlap and are rejected on the same host or when
  either accepts all hosts. Distinct hosts may reuse a path.
- The service page and the `admin`, `healthz`, `readyz`, `metrics`,
  `repositories` and `v2` namespaces stay reserved even with `path: /`.
  Docker/OCI always uses `/v2/`. Omit its `path` field. A Docker host
  cannot also be explicitly assigned to a root mount.
- For npm and Composer, omitting `path` preserves named access and the
  optional host-root alias. An explicit path replaces both. Set
  [public_url](registries.md#configure-public-urls) to the external
  HTTPS base including the prefix when a proxy terminates TLS.
- Changing a mount preserves cached artifacts. Update client URLs and
  lockfiles as needed. Prefetch targets stay relative to the repository.

## Validate and apply

For Compose, validate both layers before replacing the container.

```sh
docker compose config --quiet &&
docker compose run --rm --no-deps bandar config validate -config /etc/bandar.yaml &&
docker compose up -d --force-recreate --wait
```

For a standalone installation, both commands default to `bandar.yaml` in
the working directory. Use `-config` to choose another file.

```sh
bandar config validate -config bandar.yaml &&
bandar serve -config bandar.yaml
```
