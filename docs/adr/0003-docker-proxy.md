# 0003 Public Docker pulls

**Status** Accepted for preview

**Context** Registry clients expect a single root at /v2/. APT routes include
a configured repository name.

**Decision** Reserve /v2/ for one optional Docker origin. Use a separate
cache identity with fixed upstream manifest types. The OCI adapter handles
anonymous Hub tokens, selected HTTPS blob redirects and digest headers.
The engine compares declared and requested digests before verified storage.

**Alternatives** Host routing would allow multiple registries and require
host trust configuration. A second cache would duplicate lifecycle management.

**Consequences** No storage migration. All callers share anonymous access.
Clients must support modern Docker and OCI representations. Additional CDN
hosts require review. Cold HEAD fills the entire object.

**Verification** Test redirect restrictions, descriptor validation, route isolation,
write rejection and digest failures, then pull a fixture with Docker Engine.

**Related decisions** [Core architecture](0001-architecture.md)
