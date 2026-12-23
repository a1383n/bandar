# Beta 4 release notes

Compose now requires a local `bandar.yaml`. Before updating, copy your
active configuration outside the checkout and back up the stopped volume.
Restore the configuration as `bandar.yaml` in the project root. Retain the
previous Compose project name to reuse the volume. The pilot overlay was
removed. Use `BANDAR_IMAGE` instead of `BANDAR_PILOT_IMAGE` and explicitly
select the release image. The default image is now `bandar:local`.

For new installs copy [the starter](../../bandar.example.yaml), remove
unused repositories and follow the [deployment guide](../production.md).
The starter includes all five types. There is no storage schema change.
For rollback restore the previous image, Compose files and matching backup.

## Beta 3 release notes

Beta 3 includes the seven dependency updates after v0.1.0-beta.2.
Docker builds use Go 1.27.5 and Alpine 3.25. The Go module baseline
remains 1.26.12. The SQLite driver moves to 0.39.0 with its new WASM
dependency. YAML moves to 3.0.6 and x/sys to 0.51.0. Release checks
use QEMU action 4.4.0 and Buildx action 4.4.1.

Use the [deployment guide](../production.md) to select the published Linux amd64
image. Back up the entire stopped cache before upgrading. No Bandar
schema changes are included. Restore the matching beta.2 snapshot
and image if rollback is needed.

## Beta 2 background

Beta 2 introduced read-only public Docker
registries, public npm and Composer 2 proxies, Alpine repositories,
verified file recovery, optional refresh and cache administration.
The [pilot guide](PILOT.md) covers isolated validation on loopback.

- Alpine preserves signed index and package bytes for apk verification.
  Encoded responses are rejected. Keep apk signature checks enabled.
- npm rejects malformed or contradictory integrity data. Test existing
  lockfiles for direct upstream URLs before moving CI traffic.

The automated image target
is Linux amd64. ARM64 remains under evaluation.

- Docker supports public pull-through caching only. Preserve the Host header
  and route each configured registry hostname to its own /v2/ endpoint.
- APT server verification now rejects duplicate SHA256 or SHA512 entries,
  malformed digests and conflicting sizes for the requested canonical index.
  A valid pair still selects SHA512 regardless of section order.
- GET / exposes the service version. Restrict it at the reverse proxy if
  needed. Use /readyz for traffic checks and /healthz for liveness.

## Install and operate

Follow the [pilot guide](PILOT.md) for an isolated installation.
For a field trial, start with [the sample](../../bandar.example.yaml),
set a persistent private data directory such as /var/lib/bandar and use the
actual registry hostname. Keep the listener on loopback behind TLS. Replace
example origins with approved ones. Mount distribution keyrings read-only
when verifying APT on the server. Keep client signature checks enabled.

Example Nginx locations inside separate TLS virtual hosts with matching DNS.
Use only /v2/ on a registry host and only /repositories/ on an APT host.
Keep admin and metrics private.

```nginx
location /v2/ {
    proxy_pass http://127.0.0.1:18088;
    proxy_set_header Host $host;
    proxy_buffering off;
    proxy_read_timeout 600s;
}
location / { return 404; }
```

Validate the configuration with the new binary before switching. For backups,
stop the process, snapshot the entire data directory including SQLite sidecars
and blobs together, and save config and keyrings separately. Restore to an
empty directory with original ownership and permissions. Start one instance,
check /readyz and verify a known artifact. Roll back using the previous
binary, configuration and matching snapshot.

For 400 responses check Host and path preservation. For 503 follow Retry-After
and check concurrent downloads and sweep activity. For 502 check origin
availability, space, artifact limits, signatures and expiry. Do not disable TLS
or archive verification to troubleshoot.

## Release gate

[Pilot evidence](plans/beta-2-pilot.md). Pushes to dev may publish a dev
image. Master pushes can publish a beta. See [release verification](STATUS.md#release-baseline).
