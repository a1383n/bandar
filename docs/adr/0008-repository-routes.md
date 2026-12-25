# ADR 0008. Select repositories by host and path

**Status** Accepted

**Context** A shared mirror hostname can serve several package archives.
Operators need stable client URLs independent of internal repository names.

**Decision** Validate host and prefix collisions at startup. Resolve the
public route in the gateway and pass the relative path to the existing
adapter. Preserve the named namespace, OCI routes, local endpoints and
legacy registry aliases. Explicit paths replace previous public aliases.

**Alternatives** Proxy rewrites require separate configuration and complicate
archive link generation. Longest-prefix matching can silently redirect part
of an existing archive to another origin when a repository is added.

**Consequences** Route changes require client updates. Existing cache
identities and storage formats stay unchanged. Named paths retain direct
lookup. Custom requests scan at most 256 configured repositories.

**Verification** Exercise collisions, host and path isolation, cache reuse,
scoped npm archive links and reserved paths with local origins.

**Related decisions** [Architecture](0001-architecture.md) and
[registry links](0006-registry-links.md).
