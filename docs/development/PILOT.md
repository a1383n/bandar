# Bandar field trial

## Published Beta 3 from a source checkout

Use the Compose file from the Beta 3 tag on a Linux amd64 test host.
The older offline bundle has its own instructions below. Keep the variable
exported for every Compose command. The pilot never pulls automatically.
Use a fresh project name if the default volume already contains trial data.

```sh
export BANDAR_PILOT_IMAGE=ghcr.io/a1383n/bandar:0.1.0-beta.3
docker pull "$BANDAR_PILOT_IMAGE"
docker compose -f compose.pilot.yaml config --images
docker compose -f compose.pilot.yaml up --no-build --wait --wait-timeout 90
docker compose -f compose.pilot.yaml exec -T bandar bandar version
curl -fsS http://127.0.0.1:18088/readyz
```

Expect 0.1.0-beta.3. Continue with [repository tests](#test-before-routing-traffic).

## Local 0.1.0-beta.2-rc.1 bundle

This is a local working-tree candidate based on a16077a, not a published
GitHub release. The image is for Linux amd64. The standalone binaries are
for Linux amd64 and arm64. ARM64 was exercised through emulation only.

## Start from the extracted bundle

Use a test host with Docker Compose v2, curl and free space for the cache.
The sample limits blobs and staging to 20 GiB. Allow additional room for
SQLite, logs and images. Confirm that port 18088 and the Compose project
name bandar-beta2-pilot are unused. Use a fresh project name with -p if
needed and keep that name for every Compose command.

```sh
sha256sum -c SHA256SUMS
docker load -i bandar-image.tar
docker run --rm --pull never bandar:0.1.0-beta.2-rc.1 version
docker compose -f compose.pilot.yaml config --quiet
docker compose -f compose.pilot.yaml up --no-build --wait --wait-timeout 90
curl -fsS http://127.0.0.1:18088/readyz
curl -fsS http://127.0.0.1:18088/metrics | grep '^bandar_build_info'
```

Check the archive checksum from a trusted source before extraction.
The inner manifest checks files before you customize them. The bundled
image uses UID 65532, a dedicated volume and no administrative token.
Do not start a second process against an existing cache.

For a source checkout, first build the candidate locally instead of
loading the tar. Use the same Compose commands from the repository root.

```sh
docker build --platform linux/amd64 --build-arg BANDAR_VERSION=0.1.0-beta.2-rc.1 -t bandar:0.1.0-beta.2-rc.1 .
```

For bare Linux, select the matching binary and use a separate writable
directory. Install gpgv only for optional server-side APT verification.

```sh
./bandar-linux-amd64 config validate -config configs/pilot.yaml
./bandar-linux-amd64 serve -config configs/pilot.yaml
```

## Test before routing traffic

The following opt-in requests contact public repositories. Probe only
the origins you plan to use. Check network and rate limits on failures.

```sh
set -e
base=http://127.0.0.1:18088
for path in repositories/debian/dists/stable/InRelease \
  repositories/ubuntu/dists/noble/InRelease \
  repositories/ubuntu-security/dists/noble-security/InRelease \
  repositories/alpine/v3.23/main/x86_64/APKINDEX.tar.gz \
  repositories/npm/is-number repositories/composer/p2/psr/log.json \
  v2/library/alpine/manifests/latest
do
  curl -fsS --max-time 60 -o /dev/null -w "%{http_code} $path\n" "$base/$path"
done
docker compose -f compose.pilot.yaml restart bandar
curl -fsS --retry 10 --retry-all-errors --retry-delay 1 "$base/readyz"
curl -fsS "$base/repositories/npm/is-number" -o /dev/null
docker compose -f compose.pilot.yaml logs --tail 12 bandar
```

Expect HTTP 200 and a cache hit on the repeated npm request while fresh.
A manifest probe alone does not test the image layers. Exercise an actual
pull and your dependency lockfiles from a disposable runner. Compare the
installed versions and trusted checksums with the direct baseline. Run the
same build in a second clean workspace and compare upstream bytes and errors.

## Network and rollout

Keep the loopback binding. Expose only required repository paths via your
authenticated TLS proxy. Preserve Host and path encoding. Keep /metrics,
administration and health endpoints internal. In configs/pilot.yaml set
public_url for npm and Composer to the full external HTTPS repository root,
including /repositories/npm/ or /repositories/composer/. Composer requires
a trusted HTTPS endpoint. Restart the service after changes. Keep client
signature checks and certificate validation enabled. Avoid public ingress.

Start with a single disposable CI runner. Watch disk use, memory, hit and
miss counts, upstream errors and response latency for a full build cycle.
Stop expansion on digest discrepancies, unexpected direct downloads,
persistent 5xx responses or growing disk usage close to capacity.
The pilot has no guarantee of offline installation. Search requires upstream
access. Private registries, publishing and audit forwarding are unsupported.

## Rollback

Restore the test client's original sources and matching lockfiles. Stop the
pilot with `docker compose -f compose.pilot.yaml down`. This preserves the
dedicated volume. For any in-place upgrade, stop the old process and back up
the entire directory, SQLite sidecars, configuration and keys before switching.
Roll back using the previous version and a matching copy of that snapshot.
Do not point two releases at one active directory.
