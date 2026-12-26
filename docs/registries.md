# Public npm and Composer 2 proxies

Bandar serves public package information and archives using GET and HEAD.
Installation, updates, inspection and search are in preview. Publishing,
login, audit forwarding, private registries and Git dependencies are outside
this scope. Clients may still run scripts or contact third parties. Use
network policy if a build must only reach Bandar.

## Start a separate instance

From the checkout, build the binary and run the [example](../bandar.example.yaml)
with a fresh directory. Leave an existing service and its database alone.

```sh
make build
BANDAR_DATA="$(mktemp -d)" BANDAR_LISTEN=127.0.0.1:18088 \
  ./bin/bandar serve -config bandar.example.yaml
```

Check the HTTP listener from a second shell.

```sh
base=http://127.0.0.1:18088/repositories
npm view is-number version --registry="$base/npm/"
curl -fsS "$base/composer/p2/psr/log.json" -o /dev/null
```

For Compose, merge the repository entries into the mounted configuration,
then restart the service. When testing a checkout, build the image from
that revision. The standard APT configuration remains unchanged.

## Configure public URLs

Every entry needs a unique name, a type and an explicit upstream. Use
HTTPS for public origins. Keep private address access disabled outside
controlled fixtures. Both routes use the same repository cache.

```yaml
repositories:
  - name: npm
    type: npm
    # max_metadata_bytes: 67108864  # 64 MiB
    upstream: https://registry.npmjs.org
    host: npm.example.org
    public_url: https://npm.example.org/
    metadata_ttl: 5m
    stale_if_error: 1h
  - name: composer
    type: composer
    upstream: https://repo.packagist.org
    host: composer.example.org
    public_url: https://composer.example.org/
    metadata_ttl: 5m
```

- With a [custom path](configuration.md#repository-routing), use that prefix
  for both client requests and public URLs.
- Without a custom path, access uses `/repositories/<name>/`. Optional `host` also enables
  access at the root of that DNS name. Configure DNS and TLS separately.
- Set `public_url` to the complete client-facing repository root, including
  any prefix, for example `https://packages.example.org/repositories/npm/`.
  This fixes generated links for both access methods. Clients need access
  to that address. Forward the original Host and preserve encoded paths.
- Without this setting Bandar derives links from direct HTTP/TLS requests
  for the configured host, localhost, loopback or the socket's local IP.
  Forwarded headers are ignored. Set the external HTTPS URL when terminating TLS
  at a proxy. Restrict access to trusted networks.

## Client examples

Replace example domains with the actual TLS endpoints. Work in a disposable
project first. Keep certificate validation and client integrity checks enabled.

| Client | Configuration for a project | First install | Repeat using the lock |
| --- | --- | --- | --- |
| npm | `.npmrc` with `registry=https://npm.example.org/` | `npm install` | `npm ci` |
| Yarn Classic | `.yarnrc` with `registry "https://npm.example.org/"` | `yarn install` | `yarn install --frozen-lockfile` |
| pnpm | `.npmrc` with `registry=https://npm.example.org/` | `pnpm install` | `pnpm install --frozen-lockfile` |
| Bun | `bunfig.toml` with `registry = "https://npm.example.org/"` under `[install]` | `bun install` | `bun install --frozen-lockfile` |

For Composer 2, merge these entries into the root composer.json in the
order shown. Retain the project's own requirements. Disabling default
Packagist access here prevents duplicate direct registry lookups.

```json
{
  "repositories": [
    {"type": "composer", "url": "https://composer.example.org/"},
    {"packagist.org": false}
  ]
}
```

```sh
composer install --prefer-dist
composer show --all psr/log
composer search psr
npm view is-number version
npm search is-number
```

Use `npm update` or `composer update` for intentional dependency upgrades.
Audit results are not provided by Bandar. Keep a separate dependency
review process. A successful install is not an audit result.

## Existing projects and rollback

npm clients can request standard tarball paths such as
`pkg/-/pkg-1.0.0.tgz` and `@scope/pkg/-/pkg-1.0.0.tgz` through Bandar.
If the client already routes these requests to Bandar, keep the lockfile
unchanged and run the frozen install. Absolute URLs pinned to another host
can bypass Bandar. Check the client registry settings and access logs.

Bandar resolves the path against the configured origin's package metadata
and shares the generated link's cache entry and integrity checks. An unlisted
path returns 404. Offline installs through standard paths require both usable
package metadata and cached archives. Generated links remain supported.

1. Save the original client configuration and lockfile on a branch.
2. Apply the registry configuration. Inspect resolved tarball and dist URLs.
   Refresh existing URLs once where needed, using the project's pinned
   package manager. For Composer try `composer update --lock --no-install`
   and inspect the resulting URLs. Registry changes may leave old URLs intact.
3. Compare every package version, reference and integrity value with the
   original. Reject unexpected changes. Avoid deleting the lockfile or
   running a broad update just to migrate. Verify the frozen install in a
   clean workspace with a new client cache and check proxy traffic.
4. To revert, restore the client configuration and matching lockfile together.
   Remove npm and Composer entries before starting an older Bandar release.
   No SQLite schema migration is required.

## npm metadata traffic

```yaml
repositories:
  - name: npm
    type: npm
    upstream: https://registry.npmjs.org
    metadata_ttl: 5m
    metadata_max_ttl: 1h
```

Bandar requests gzip for npm package metadata. Both the compressed stream and
decoded JSON have a size bound. Installation requests that prefer
`application/vnd.npm.install-v1+json` have their own cache key and validators.
A full document can satisfy an installation during an outage. Requests for
full metadata never use abbreviated documents. Archive keys remain shared.

Expired package documents use available ETag or Last-Modified validators,
including when needed for an archive miss. Concurrent requests share a fill.
A 304 without Cache-Control inherits the stored origin limit. Legacy entries
without that information remain conservative until a fresh policy arrives.

With the example above, a document of at least 8 MiB progresses from 5 to 10,
20, 40 and 60 minutes after consecutive unchanged responses (304 or identical
bytes). Documents of 1 to 8 MiB double every second confirmation. Smaller
documents keep the base cap. A changed document resets to the base. Origin
directives, Age and Expires can shorten each interval. Omitting the maximum
keeps the previous fixed cap. See [traffic counters](../monitoring/README.md).

## Operation and limits

- Before rewriting, JSON metadata is capped at 64 MiB by default for npm and 16 MiB
  for Composer. Set `max_metadata_bytes` per npm repository up to 128 MiB.
  The global `max_artifact_bytes` storage limit still applies. Larger npm responses can increase peak memory use during
  concurrent validation and rendering. Links are generated
  per response. Search requests bypass storage, use bounded queries and
  responses up to 2 MiB, and require a working upstream. The official
  Packagist search endpoint uses packagist.org. Custom registries need
  compatible p2 and search.json endpoints.
- Archive links bind an upstream URL to a metadata resource. On a cold
  miss Bandar checks that mapping again. A removed release or changed URL
  can require a lockfile refresh. Same-origin archives and public GitHub
  API zipballs for a full commit with the matching codeload redirect are
  supported. Other external archive hosts, expiring signed URLs and source
  checkouts are unsupported.
- npm SHA-512 and SHA-256 integrity records are verified before publication.
  Legacy SHA-1 fields remain for clients. A local blob ID does not authenticate
  an archive. Archives without a supported expected digest use the repository
  freshness limit and the global offline policy.
- The proxy selects anonymous requests from two fixed Accept values. It discards
  the public npm CDN bot cookie only on explicitly public responses.
  Shared-cache restrictions still apply. During an outage, fresh hits work.
  Eligible metadata and archives follow the [offline policy](configuration.md#offline-use).
- With access logs enabled, check `cache_result` for miss then hit on the
  archive. Inspect repository counters at `/metrics`. A 400 can indicate an
  unrecognized authority. Check public_url and the proxy Host header.
  A 502 can indicate an unsupported destination or failed validation.

## Run the client test

On Linux install Python 3, OpenSSL and the clients under test. The script
serves local fixtures and creates a short-lived TLS certificate for Composer.
The full run needs all five tools. Append client names to select a subset.

```sh
make build
python3 tests/e2e/registry_clients.py bin/bandar
python3 tests/e2e/registry_clients.py bin/bandar npm composer
```

The test checks installed files and counts origin downloads across repeat
installs. Client update checks may still access the network. The default Go
tests use local fixtures without requiring these external tools.
