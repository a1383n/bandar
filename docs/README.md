# Bandar operator and developer guides

Bandar brings APT, Alpine apk, Docker/OCI, npm and Composer 2 together
behind one self-hosted repository proxy and cache. Start with the
[local Compose setup](../README.md#quick-start) or try the standalone binary below.
For a source checkout, copy [bandar.example.yaml](../bandar.example.yaml) to `bandar.yaml` once,
then [add repositories](../README.md#add-a-repository) in your own file.
For a pinned Linux amd64 deployment see [production setup and rollback](production.md).

## Try all five repository types

From a Linux source checkout with Go, GNU Make and curl, run the
local `bandar.yaml` on a free loopback port.
Use a fresh test directory. Keep it until you finish restart tests.

```sh
make build
./bin/bandar config validate
export BANDAR_DATA="$(mktemp -d)"
BANDAR_LISTEN=127.0.0.1:18088 ./bin/bandar serve
```

In a second terminal, test the routes you intend to use. The readiness
probe is local. The loop contacts public repositories on a cold cache.

```sh
base=http://127.0.0.1:18088
curl -fsS "$base/readyz"
for path in repositories/debian/dists/stable/InRelease \
  repositories/alpine/v3.23/main/x86_64/APKINDEX.tar.gz \
  repositories/npm/is-number repositories/composer/p2/psr/log.json \
  v2/library/alpine/manifests/latest
do
  curl -fsS --max-time 60 -o /dev/null -w "%{http_code} $path\n" "$base/$path" || break
done
```

Repeat the probes and inspect the first terminal for cache results.
Metadata probes alone cannot verify a complete installation. Use a
disposable client with normal signature and TLS settings. Stop the
foreground server with Ctrl+C. Keep the same data directory for a restart.

## Configure clients

| Task | Guide |
| --- | --- |
| Keep APT suites, components and keys | [Debian and Ubuntu](../README.md#configure-apt-clients) |
| Route apk indexes and packages | [Alpine](alpine.md) |
| Select a Docker registry by hostname | [Registry routing and management](development/PROXY_PREVIEW.md) |
| Configure npm, Yarn Classic, pnpm, Bun or Composer 2 | [Public URLs, archives and lockfiles](registries.md) |

## Operate the service

- [Configuration reference](configuration.md) lists all YAML options, defaults and environment variables.
- [Security](../SECURITY.md) explains the trust boundary and private reporting.
- [Monitoring](../monitoring/README.md) includes Prometheus queries and Grafana setup.
- [Performance](performance.md) compares warm responses, refetches and overload.
- [Troubleshooting](../README.md#troubleshooting) and [support](../SUPPORT.md) cover common failures.
- [Beta notes](development/BETA.md) cover upgrade and rollback.

## Work on Bandar

Start with the [request flow](architecture/overview.md) and
[design decisions](adr/0001-architecture.md). Check [current limits](development/STATUS.md)
and [priorities](development/ROADMAP.md) before proposing a change.
Follow the [contribution guide](../CONTRIBUTING.md) and
[engineering standards](development/STANDARDS.md).
