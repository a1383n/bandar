# Isolated field trial

Use the same [starter file](../../bandar.example.yaml) and Compose service as
[production](../production.md). Use a separate checkout with a fresh project
name, cache volume and loopback port. Run these commands in the same shell.
Keep the project name and port for subsequent maintenance.

```sh
set -eu
test -f bandar.yaml || cp bandar.example.yaml bandar.yaml
export COMPOSE_PROJECT_NAME=bandar-pilot
export BANDAR_PORT=18088
export BANDAR_IMAGE=bandar:pilot
docker compose up -d --build --wait --wait-timeout 90
curl -fsS http://127.0.0.1:18088/readyz
```

This tests the current checkout. To test a release, select its pinned image
using the production guide and replace `--build` above with `--no-build`.
The original [Beta 2 bundle instructions](https://github.com/a1383n/bandar/blob/v0.1.0-beta.3/docs/development/PILOT.md)
apply only to the archived bundle.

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
docker compose restart bandar
curl -fsS --retry 10 --retry-all-errors --retry-delay 1 "$base/readyz"
curl -fsS "$base/repositories/npm/is-number" -o /dev/null
docker compose logs --tail 12 bandar
```

Expect HTTP 200 and a cache hit on the repeated npm request while fresh.
A manifest probe alone does not test the image layers. Exercise an actual
pull and your dependency lockfiles from a disposable runner. Compare the
installed versions and trusted checksums with the direct baseline. Run the
same build in a second clean workspace and compare upstream bytes and errors.

## Network and rollout

Keep the loopback binding. Expose only required repository paths via your
authenticated TLS proxy. Preserve Host and path encoding. Keep /metrics,
administration and health endpoints internal. In bandar.yaml set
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
pilot with `docker compose down`. This preserves the
dedicated volume. For any in-place upgrade, stop the old process and back up
the entire directory, SQLite sidecars, configuration and keys before switching.
Roll back using the previous version and a matching copy of that snapshot.
Do not point two releases at one active directory.
