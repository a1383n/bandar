# Alpine Linux repositories

Bandar proxies apk indexes and packages on demand. Clients retain their
own keys and verify signatures. The server requires no apk tools or Alpine
keyring. See [ADR 0007](adr/0007-alpine.md).

## Start Bandar

Merge the repository entry from [bandar.example.yaml](../bandar.example.yaml)
into your existing configuration and restart Bandar. For a separate local
test from a Linux checkout, run

```sh
make build
BANDAR_DATA="$(mktemp -d)" BANDAR_LISTEN=127.0.0.1:18088 \
  ./bin/bandar serve -config bandar.example.yaml
```

```yaml
repositories:
  - name: alpine
    type: alpine
    upstream: https://dl-cdn.alpinelinux.org/alpine
    metadata_ttl: 5m
```

Use a trusted HTTPS endpoint reachable by the client. A container's loopback
address refers to the container itself. The public gateway has no client
login. Apply access controls before exposing it beyond localhost.

## Configure apk

Save a copy of /etc/apk/repositories. Replace just the matching mirror
prefix, keeping branch, component and repository tags intact. For example,
on Alpine 3.23 the resulting entries might be

```text
https://bandar.example.org/repositories/alpine/v3.23/main
https://bandar.example.org/repositories/alpine/v3.23/community
```

Replace the example hostname with your own. Keep edge clients on edge.
Do not add edge/testing to a stable installation. apk supplies the
architecture suffix. For a mirror already rooted at a branch or component,
omit that prefix from the client path.

```sh
apk update
apk add jq
```

For an image build with the default official mirror, preserve the image's
branch by changing only the URL prefix.

```dockerfile
FROM alpine:3.23
RUN sed -i 's|https://dl-cdn.alpinelinux.org/alpine/|https://bandar.example.org/repositories/alpine/|g' /etc/apk/repositories \
    && apk add --no-cache jq
```

The client flag `--no-cache` does not disable Bandar's shared cache.
Repeat the install in a clean container. Check the [repository metrics](../monitoring/README.md)
and access log for a hit on the second download.

## Cache behavior

- GET and HEAD support APKINDEX.tar.gz, Packages.adb and .apk archives
  under architecture paths. Directory listings and query parameters are unsupported.
- Index freshness is capped by metadata_ttl (one minute when omitted).
  Archives use a 24-hour ceiling. Upstream restrictions still apply.
  For a 200 archive response with neither Cache-Control nor Expires, the
  local 24-hour window starts at receipt even if the CDN reports an older
  Age. The server omits Origin on upstream requests so the CDN's Origin
  variant stays constant.
- Expired objects require successful revalidation. Fresh hits survive a
  mirror outage. No stale fallback is available. Alpine rejects keyring,
  require_valid_until, nonzero stale_if_error, host and public_url.
- Blob and staging limits apply to indexes and packages. Use
  [prefetch or admin controls](development/PROXY_PREVIEW.md#management)
  with a relative path such as v3.23/main/x86_64/APKINDEX.tar.gz.
- A complete corrupt upstream file can be cached. Keep signature checking
  enabled. Confirm the branch, keys, clock and mirror contents. After
  correcting the origin, invalidate the affected relative path using the
  local admin endpoint and retry apk update and installation.
- Restore the original repositories file and run apk update before removing
  the server entry. There is no storage migration.

## Reproduce the checks

Default Go tests use local HTTP fixtures. The following optional commands
run from a Linux amd64 checkout with Docker. Build the disposable test image
with network access, then run the signed v3 fixture with networking disabled.
The script generates a temporary signing key inside the disposable container.

```sh
CGO_ENABLED=0 go build -o bin/alpine-test ./cmd/bandar
docker build -t bandar-alpine-fixture - <<'EOF'
FROM alpine:3.23
RUN apk add --no-cache openssl python3
EOF
docker run --rm --network none -v "$PWD:/src:ro" bandar-alpine-fixture \
  sh /src/tests/e2e/alpine-v3.sh
```

The live check contacts the public Alpine CDN and uses two independent
client roots per image. It expects no extra misses during the second install.
The CDN may require revalidation if the index is already old.

```sh
for version in 3.22 3.23; do
  docker run --rm -v "$PWD:/src:ro" "alpine:$version" \
    sh /src/tests/e2e/alpine-live.sh || exit 1
done
```
