# Deploy Bandar on a Linux server

This guide uses one Linux amd64 server, Docker Compose v2 with `--wait`,
Bash, Git and curl. Beta 4 is a pre-release. Start with one disposable
runner and keep the previous service available through the trial.

## 1. Prepare the host

Reserve port 8088 on loopback. Use a local disk with room for the default
20 GiB cache plus SQLite, logs, images and backups. Only one process can
own the volume. Use a private checkout. These steps assume a fresh install.

```bash
git clone --branch v0.1.0-beta.4 https://github.com/a1383n/bandar.git bandar-prod
cd bandar-prod
git rev-parse HEAD
docker compose version
cp bandar.example.yaml bandar.yaml
chmod 644 bandar.yaml
vi bandar.yaml
```

Keep the current Compose file and record its revision. Remove unused
repositories from the single list. Keep Debian for the test below or
substitute another configured route. Adjust the storage and artifact
limits and `downloads` for your host. UID 65532 must be able to read
the mounted file. Keep credentials out of YAML.

For remote npm and Composer clients, uncomment each entry's `public_url`
and replace the example hostname with your trusted HTTPS endpoint.
Preserve the full repository path. Keep client signatures and TLS
verification enabled. Review the [trust model](../README.md#cache-and-trust).

## 2. Choose one release image

Use the same Bash session for setup. Choose A or B. Do not use
`docker compose up --build` for a pinned deployment. That builds the
working tree instead of running the selected release.

### A. Pull the published image

For restricted packages, authenticate with `docker login ghcr.io` using
package read access. Without registry access, use B. Verify the digest
against the release job before starting.

```bash
set -e
image=ghcr.io/a1383n/bandar:0.1.0-beta.4
docker pull "$image"
BANDAR_IMAGE=$(docker image inspect "$image" --format '{{range .RepoDigests}}{{println .}}{{end}}' | grep '^ghcr.io/a1383n/bandar@sha256:' | head -1)
test -n "$BANDAR_IMAGE"
export BANDAR_IMAGE
echo "$BANDAR_IMAGE"
```

### B. Build from the release tag

Build only the tagged source. Leave the current Compose file in place.
The local build has its own image ID. Record it for rollback.

```bash
set -eo pipefail
git fetch origin tag v0.1.0-beta.4
git rev-parse v0.1.0-beta.4
export BANDAR_IMAGE=bandar:0.1.0-beta.4-source
git archive --format=tar v0.1.0-beta.4 | docker build --platform linux/amd64 \
  --build-arg BANDAR_VERSION=0.1.0-beta.4 -t "$BANDAR_IMAGE" -
docker image inspect "$BANDAR_IMAGE" --format '{{.Id}}'
```

## 3. Validate and start

Save the selected image in Compose's Git-ignored `.env` once. The check
protects existing settings. For an existing installation edit the
`BANDAR_IMAGE` line directly. Shell variables override values in this file.

```bash
set -eu
test ! -e .env
printf 'BANDAR_IMAGE=%s\n' "$BANDAR_IMAGE" > .env
unset BANDAR_IMAGE
docker compose config --images
test "$(docker compose run --rm --no-deps -T bandar version)" = 0.1.0-beta.4
docker compose run --rm --no-deps -T bandar config validate -config /etc/bandar.yaml
docker compose up -d --no-build --pull never --wait --wait-timeout 90
docker compose ps
curl -fsS http://127.0.0.1:8088/readyz
docker compose exec -T bandar bandar version
```

Expect a healthy service and version `0.1.0-beta.4`. Inspect failures
with `docker compose logs --tail 100 bandar`. Check the upstream separately.

```bash
url=http://127.0.0.1:8088/repositories/debian/dists/stable/InRelease
curl -fsS --max-time 60 "$url" -o /dev/null
curl -fsS --max-time 60 "$url" -o /dev/null
docker compose logs --tail 12 bandar
```

Expect a miss then a hit on an initially empty cache while the entry is fresh.

## 4. Restrict network access

Keep the default loopback binding. On the same host, place these rules in
a dedicated Nginx HTTPS server with a trusted certificate and your DNS
name. Replace the example network with your runner subnet. Enable only
the paths clients use. Keep metrics, administration and probes internal.

```nginx
allow 192.0.2.0/24;
deny all;
location /repositories/ {
    proxy_pass http://127.0.0.1:8088;
    proxy_set_header Host $host;
    proxy_buffering off;
    proxy_read_timeout 600s;
}
location /v2/ {
    proxy_pass http://127.0.0.1:8088;
    proxy_set_header Host $host;
    proxy_buffering off;
    proxy_read_timeout 600s;
}
location / { return 404; }
```

Validate with `sudo nginx -t` before `sudo systemctl reload nginx`.
From an allowed client repeat the download over HTTPS and confirm that
`/metrics` returns 404. Verify a client outside the subnet cannot fetch
packages. Repeat a real build with empty client caches and test a full
image pull. Watch [upstream traffic, disk usage and errors](../monitoring/README.md)
before expanding access. Stop rollout on digest mismatches or persistent 5xx.

## 5. Edit, back up and recover

Validate edits before replacing the container. Recreating preserves
the named volume and picks up files replaced by editors.

```bash
docker compose run --rm --no-deps -T bandar config validate -config /etc/bandar.yaml &&
docker compose up -d --no-build --pull never --force-recreate --wait --wait-timeout 90
```

Before upgrading, drain traffic and stop the process. Save the complete
volume, including SQLite sidecars, and keep the previous image available.
Back up mounted keyrings separately. Store the backup outside the checkout.

```bash
set -eu
umask 077
backup=$(mktemp -d "$HOME/bandar-backup.XXXXXXXX")
cp bandar.yaml compose.yaml .env "$backup/"
git rev-parse HEAD > "$backup/revision"
docker compose exec -T bandar bandar version > "$backup/version"
docker compose stop bandar
docker compose run --rm --no-deps -T --entrypoint tar bandar -C /data -czf - . > "$backup/data.tar.gz"
tar -tzf "$backup/data.tar.gz" >/dev/null
printf 'Backup saved in %s\n' "$backup"
```

To resume without upgrading run `docker compose start bandar`. For an
upgrade, obtain the next image, update the pin in `.env`, validate the
configuration and repeat the startup checks with the new expected version.

For rollback, stop the failed instance. Restore a trusted backup to a
fresh directory and a new project with an empty volume. Keep the failed
volume intact. Set `backup` to the path printed above in a new shell.

```bash
set -eu
docker compose stop bandar
restore=$(mktemp -d "$HOME/bandar-restore-XXXXXXXX")
cp "$backup"/{bandar.yaml,compose.yaml,.env} "$restore/"
cd "$restore"
unset BANDAR_IMAGE COMPOSE_PROJECT_NAME
chmod 644 bandar.yaml
docker compose run --rm --no-deps -T --entrypoint tar bandar -C /data -xzf - < "$backup/data.tar.gz"
docker compose run --rm --no-deps -T bandar config validate -config /etc/bandar.yaml
docker compose up -d --no-build --pull never --wait --wait-timeout 90
test "$(docker compose exec -T bandar bandar version)" = "$(cat "$backup/version")"
curl -fsS http://127.0.0.1:8088/readyz
```

Verify a known artifact and digest before routing clients back. Keep the
restore directory as the active Compose project. Never remove the data
volume during routine updates.
