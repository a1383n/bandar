# ADR 0006. Render public registry links at the gateway

**Status** Accepted

**Context** npm and Composer clients retain absolute archive links. Two clients
can address the same repository through different public endpoints.

**Decision** Keep validated upstream JSON in the existing store. Render URLs
at response time using public_url or a verified request authority. Resolve
archive identifiers against repository metadata on a miss. Keep external
destination exceptions in the protocol adapter.

**Alternatives** Storing rewritten JSON would require independent variants
per public endpoint. A generic URL relay would delegate origin choice to clients.

**Consequences** No database migration. A cold archive fetch may require an
extra metadata request. Previously generated links require the corresponding
release to remain in upstream metadata on a cold cache.

**Verification** Compare two public endpoints, repeat downloads and reject
unlisted destinations and mismatched archive digests.

**Related decisions** [Architecture](0001-architecture.md), [Docker](0003-docker-proxy.md).
