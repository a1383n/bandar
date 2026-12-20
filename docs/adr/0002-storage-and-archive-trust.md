# ADR 0002 — Local publication and archive trust

**Status** — Accepted for the development implementation.

## Context and decision

Persist reusable public APT resources with bounded I/O. Use ncruces SQLite
through database/sql with an embedded WASM build, CGO disabled, one connection,
WAL, and versioned SQL migrations. Publish SHA-256 files through hard links
after length and digest checks. Sync the file and publication directories.
The caller commits a metadata row only after publication succeeds. After a
crash, a durable orphan can remain for the next sweep. Blob deduplication
requires matching content when a digest path already exists.

Use APT client trust by default. Allow an operator to add server-side archive
verification via the established `gpgv` executable and a repository-specific
binary keyring. Reuse an authenticated Release to validate canonical index
commitments within a fill, and identify the Release generation in the stored
entry. Existing clients retain protection across separate mutable-path requests.

## Alternatives and consequences

An external DB requires a separate service. CGO SQLite complicates standalone
cross-builds. The selected driver embeds a runtime with measurable startup and
memory cost. A pure-Go OpenPGP dependency was explored, but dependency download
failed in the implementation environment. The explicit verifier backend adds
a process and package dependency only when a keyring is configured.

GC removes rows before unreferenced files and runs without active readers and
publishers. A busy service can postpone reclamation. Cache storage needs a
local filesystem and a trusted operator-owned directory.

## Verification

Run the concurrent filesystem, local HTTP integration, signed fixture, and
APT client tests. Check that release generations, digest and size mismatches,
and storage recovery cannot expose rejected artifacts.

Related decision — [ADR 0001](0001-architecture.md).
