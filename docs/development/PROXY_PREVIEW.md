# APT and Docker development build

This development snapshot adds public Docker pulls, host routing, anonymous
Bearer tokens, optional refresh jobs, cache controls and repository counters.
Existing APT configurations and SQLite schema v2 remain usable. Stop the
previous process before opening its data directory. For isolated tests use
the [preview configuration](../../configs/preview.yaml) and a separate data
directory. Remove new YAML fields and Docker entries before downgrading.
Keep a backup before testing against real data.

## Try it locally

From the source root, run the development binary on Linux amd64.

```sh
bin/0.1.0-dev/bandar-linux-amd64 serve -config configs/preview.yaml
```

From another terminal, check readiness, pull an image, and inspect the
per-repository counters. The example uses the OVH Debian mirror and the third-party Abrha registry.
APT clients retain their usual archive keyrings and signature checks.

```sh
curl -fsS http://127.0.0.1:18088/readyz
docker pull 127.0.0.1:18088/library/alpine:latest
curl -fsS http://127.0.0.1:18088/repositories/debian/dists/stable/InRelease -o /dev/null
curl -fsS http://127.0.0.1:18088/metrics
```

For more than one registry, set a unique DNS hostname on every Docker entry.
Forward the original Host header through a trusted TLS proxy. Routing ignores
the port. The hostname selects a public repository and grants no private access.

```yaml
repositories:
  - name: abrha
    type: docker
    host: mirror.example.org
    upstream: https://docker.abrha.net
    metadata_ttl: 1m
    prefetch: [v2/library/alpine/manifests/latest]
    refresh_interval: 5m
    stale_if_error: 1h
  - name: hub
    type: docker
    host: hub.example.org
    upstream: https://registry-1.docker.io
```

Prefetch accepts up to 32 explicit cacheable paths per repository. A single
worker starts at boot and repeats after the configured interval (minimum
one minute), sharing download limits with clients. Use paths such as
`dists/stable/InRelease` for APT. Fetching an index does not recursively
fetch packages, image manifests or layers. Busy jobs wait for the next cycle.

The default stale window is zero. Up to 24 hours of fallback can be enabled
for previously verified APT by-hash and Docker digest paths on selected
network errors or HTTP 500, 502, 503 and 504. Revalidation directives and
signed expiry still apply. Fallback is marked with `Cache-Status` and
`Cache-Control: no-store`. Tags, pool files, mutable indexes and signed
Release files are excluded. Upstream 429 responses propagate with a valid
Retry-After value after bounded retries. There is no global rate limiter.

## Management

Set a random secret of at least 32 bytes in `BANDAR_ADMIN_TOKEN` before
starting the server to enable management. Otherwise the endpoints return
404. Only loopback peers can use HTTP Basic authentication with user
`admin` and the secret as password. Never forward /admin/ from a local
reverse proxy. Inside containers loopback refers to the container itself.

Open `http://127.0.0.1:18088/admin/` to view the read-only dashboard.
The following commands prompt for the password. Use only one action per
request and URL-encode the path when needed.

```sh
curl -u admin -X POST -H 'X-Bandar-Admin: 1' \
  'http://127.0.0.1:18088/admin/refresh?repo=abrha&path=v2/library/alpine/manifests/latest'
curl -u admin -X POST -H 'X-Bandar-Admin: 1' \
  'http://127.0.0.1:18088/admin/invalidate?repo=debian&path=dists/stable/InRelease'
```

Refresh checks upstream even during the freshness window and may join an
existing fill. Invalidation removes one mapping and leaves shared blobs to
GC. Both return 204 on success. Retry 503 when the service is idle.
Repository counters cover cache resolutions including refresh jobs. Failures
overlap misses. Bypass traffic is excluded.
