---
name: bandar-storage
description: Change filesystem blobs, SQLite metadata, content-addressable storage, migrations, eviction, capacity, or garbage collection.
---

# Bandar storage

- Read the [storage design](../../../docs/architecture/overview.md) and trace actual filesystem and database operations. The filesystem adapter currently stages under its root and uses hard-link publication. Verify same-filesystem assumptions, destination validation, and the distinction between atomic visibility and power-loss durability.
- Stream to bounded staging, hash for SHA-256 identity, validate trusted expectations, and clean temporary files on every exit. Coordinate duplicate writers and charge bytes once for shared blobs while accounting for staging and pending deletion. Handle disk-full, cancellation, and failed sync.
- Publish a valid durable blob before a database transaction exposes a reference. Specify WAL, writer contention, checkpointing and migration/rollback behavior when adding SQLite. Record crash windows around staging, publication, transaction commit and deletion. Recover orphan files and missing references with idempotent reconciliation.
- Protect pending publishers and active readers as well as committed references. Select and recheck GC candidates under a coordination scheme that closes the lookup-to-open and reference-creation races. Never delete referenced or actively used blobs.
- Test concurrent writes, reader/GC interleavings, interrupted transactions, migrations with old data, and injected I/O failures. Run relevant race tests and check filesystem/database consistency after retry or restart.
