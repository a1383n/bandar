# Standard npm tarball paths

Resolve plain and scoped npm archive paths against validated package metadata,
following [ADR 0006](../../adr/0006-registry-links.md). Keep generated links
and storage keys intact. Reject ambiguous, unlisted or disallowed URLs.
Test cold requests, cache sharing, integrity, offline operation and a frozen
npm install. The lookup adds a bounded metadata read. No migration is needed.

## Verification

Reproduced 404 for both routes before implementation. Go 1.27.5 passed
the full tests, race detector and vet. The npm CLI fixture passed with
a pre-existing lockfile and empty client cache. A separate local instance
fetched micromark-util-classify-character 1.1.0 from the public registry,
returning 200 and 2878 bytes on both cold and warm GETs.
