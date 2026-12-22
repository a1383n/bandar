# Public npm and Composer 2 proxies

Scope: read-only install, update, inspect and search for npm, Yarn, pnpm, Bun
and Composer 2. Preserve [adapter boundaries](../../architecture/overview.md),
existing repositories and SQLite data. No publish, private packages or audit.

1. Establish baseline tests and local fixture origins.
2. Validate explicit upstream, host, public_url and isolated route parsing.
3. Cache raw metadata, render per request and verify archive mappings before fills.
4. Implement npm packuments, scoped names, tarballs and search.
5. Implement Composer packages.json, p2, dist and search.
6. Verify outage, digest, redirect, resource and observability boundaries.
7. Exercise clean client installs, lock reuse and concurrent hits.
8. Document migration and verify build, vet, race and rollback.

Acceptance requires origin counters, unchanged checksums, denied untrusted
destinations, no cross-host response leakage and unchanged APT/OCI tests.
Remove new repository entries before rollback. No schema migration planned.
Track verification in [status](../STATUS.md).
