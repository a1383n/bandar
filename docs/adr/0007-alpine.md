# ADR 0007. Transparent Alpine repositories

**Status** Accepted

**Context** apk authenticates signed repository indexes and packages.
Indexes can exceed the cache engine's buffered verification limit.

**Decision** Classify indexes for freshness in the Alpine policy. Stream both
kinds of object without metadata buffering or rewriting. Use a distinct
repository identity and keep TLS, redirect and complete-write controls.

**Alternatives** Server verification would require separate trust management.
A generic file policy loses the distinction between index and archive lifetime.

**Consequences** No new service, tool or schema is needed. A complete but
untrusted upstream response may be cached. Clients must verify it. Local
blob hashes do not authorize expired fallback.

**Verification** Exercise changes of generation, conditional requests, large
indexes and rejection of corrupt content with apk.

**Related decisions** [Architecture](0001-architecture.md).
