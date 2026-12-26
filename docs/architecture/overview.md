# System architecture

A named repository binds a client route to a protocol and a configured
upstream. A single process can serve multiple repositories of the same
type or several ecosystems together. Each mapping retains its own freshness
and trust policy. Identical payloads can share physical storage.

## Request flow

```mermaid
flowchart LR
    Client[Package manager] --> Gateway[HTTP gateway]
    Gateway --> Policy[Protocol adapter]
    Gateway --> Cache[Cache engine]
    Cache --> Index[(SQLite mappings)]
    Cache --> Files[(SHA-256 blobs)]
    Cache -->|Fetch, revalidate or bypass| HTTP[Upstream transport]
    HTTP --> Origin[Configured origin]
```

Arrows summarize runtime work. The [command](../../cmd/bandar/main.go)
wires concrete adapters. [Core](../../internal/core/) defines shared
models and contracts without imports of storage or protocol implementations.
[ADR 0001](../adr/0001-architecture.md) records the dependency boundaries.

## Protocol responsibilities

| Adapter | Reusable objects | Consistency boundary |
| --- | --- | --- |
| [APT](../adr/0002-storage-and-archive-trust.md) | Release files, indexes and pool packages | Preserve signed bytes. Optional server keyrings authenticate supported metadata. Clients check packages. |
| [Alpine](../adr/0007-alpine.md) | Indexes and apk files | Keep index and package policies separate. apk verifies signatures. |
| [Docker / OCI](../adr/0003-docker-proxy.md) | Manifests, indexes and layers | Resolve tags separately from digests. Restrict anonymous token and blob destinations. |
| [npm](../adr/0006-registry-links.md) | Package metadata and tarballs | Render public links per request. Apply supported integrity checks. |
| [Composer 2](../adr/0006-registry-links.md) | Registry metadata and distribution archives | Resolve archive links from metadata. Keep search outside storage. |

## From lookup to publication

1. The gateway validates a path and selects a configured repository. The public
   upstream request uses identity encoding except for gzip-capable npm metadata.
   The cache key separates origin, repository, trust material, path and the
   normalized npm metadata variant. Raw client headers never become keys.
   [Public package registries](../adr/0006-registry-links.md) forward bounded
   search parameters outside storage. The gateway renders archive links per
   request from validated raw JSON. Distinct hosts share the repository cache.
2. On a hit, the gateway holds a lifecycle lease and serves the file through
   the standard HTTP implementation, including HEAD, ranges, and client validators.
   Equivalent misses share a bounded fill and independent waiter cancellation.
3. On a miss or expired entry, the shared transport fetches and revalidates.
   APT policy checks supported indexes against authenticated Release records
   in server verification mode.
   Upstream transport verifies TLS and controls redirects. Direct connections
   use locally vetted destination IPs. An operator-configured outbound proxy
   independently resolves and connects, so operators must enforce an
   equivalent destination policy on the proxy.
4. The filesystem store stages a bounded stream and computes local SHA-256.
   It verifies any expected digest and size before publishing via a hard link.
   The cache engine commits metadata only after the blob and directory entries
   have been synced. SQLite uses WAL and versioned migrations.
5. The process owns the data directory through an advisory file lock. Startup
   removes interrupted staging. Periodic GC tries to take an exclusive lifecycle
   lease and skips a round if a response or fill holds a shared lease. GC
   protects [offline windows](../adr/0009-offline-cache.md) during pruning, then
   deletes blobs with no remaining persisted reference.

See [the storage and trust decision](../adr/0002-storage-and-archive-trust.md)
and [status](../development/STATUS.md) for the guarantees and current limits.

[ADR 0004](../adr/0004-proxy-controls.md) extends the initial design with host
routing, management controls, and optional fallback.
[ADR 0003](../adr/0003-docker-proxy.md) defines the Docker proxy boundary.
The OCI client fixes manifest Accept types and obtains anonymous tokens
from auth.docker.io for Docker Hub. Registry responses can supply an
additional digest constraint before publication.

[ADR 0005](../adr/0005-blob-recovery.md) covers cached file verification,
repair and the limits of local corruption detection.

## Performance and failure boundaries

A cache hit avoids an origin transfer but still requires lookup and response
work. Registry metadata can incur JSON parsing and rendering on every hit.
Equivalent misses share upstream work. Distinct fills consume separate
download slots and staging capacity. A bounded queue admits the oldest
fill or bypass request with both global and repository capacity available.
A separate bounded queue limits concurrent registry rendering on hits
and misses. See [queue settings](../configuration.md). A cold HEAD can require the complete
artifact. A slow reader can hold a lease that delays garbage collection.

For example, two builders requesting the same layer through one repository
can join one fill. A second repository referencing those bytes must first
satisfy its own policy. Removing one mapping must preserve any blob still
referenced by the other. See the [workload guide](../performance.md) and
[shared-reference tests](../../tests/integration/proxy_test.go).
