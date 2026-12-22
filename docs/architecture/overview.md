# System architecture

[ADR 0001](../adr/0001-architecture.md) governs the modular monolith.
The command wires YAML configuration, HTTP gateway, APT, Alpine, OCI, npm and Composer policies, cache engine,
upstream transport, SQLite metadata, and the filesystem adapter. Core models
have no concrete protocol or storage imports.

[Alpine](../adr/0007-alpine.md) uses protocol-specific freshness policies
and streams opaque index and package bytes through the existing blob store.
The apk client verifies signatures.

1. The gateway validates a path and selects a configured repository. The public
   upstream request is a GET with an identity encoding preference. Client headers
   and query strings do not become upstream cache dimensions. The cache key
   separates origin, configured repository, trust material, and path.
   [Public package registries](../adr/0006-registry-links.md) forward bounded
   search parameters outside storage. The gateway renders archive links per
   request from validated raw JSON. Distinct hosts share the repository cache.
2. On a hit, the gateway holds a lifecycle lease and serves the file through
   the standard HTTP implementation, including HEAD, ranges, and client validators.
   Equivalent misses share a bounded fill and independent waiter cancellation.
3. On a miss or expired entry, the shared transport fetches and revalidates.
   APT policy validates Release metadata and checksum commitments when available.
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
   removes expired entries after retention or under storage pressure, then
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
