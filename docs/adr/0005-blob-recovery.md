# 0005 Verifying and repairing cached files

**Status** Accepted for development

**Context** [Local publication](0002-storage-and-archive-trust.md) verifies
incoming bytes. A later truncation or missing file could leave a usable row
pointing at unusable content.

**Decision** On Linux, hash the open descriptor before its first use and
whenever its device, inode, length or change time differs. Remember up to
4096 stamps keyed by digest. A slot collision requires verification again.
Limit concurrent disk checks to four. Reject changes during verification.
On a missing or damaged hit, attempt one unconditional refill through normal
policy and download limits. A verified staged file can replace a damaged regular
file by atomic rename. Continue syncing publication directories before the
metadata commit. Recovery uses existing leases and leaves other keys intact.

**Alternatives** Hashing every hot read would turn a small range request into
a full disk scan. Startup-only checks would miss changes during service.

**Consequences** No schema migration. First reads and slot collisions cost a
full scan. The digest is a local identifier. Origin trust still depends on
the protocol. Use trusted, exclusive local storage. Silent bit rot without
a file stamp change and edits during a response are outside the detection
guarantee. A full store can block a refill. External deletion or truncation
may cause conservative accounting until the next successful sweep.

**Verification** The recovery suite changes bytes without changing length,
truncates and removes cached files. Publication and crash tests exercise
concurrent reuse, staging cleanup and clean restart.

**Related decisions** [Proxy controls](0004-proxy-controls.md)
