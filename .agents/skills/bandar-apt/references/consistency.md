# APT consistency invariants and test scenarios

These constraints guide the proposed adapter. See [architecture](../../../../docs/architecture/overview.md)
for implementation boundaries.

| Resource | Required handling |
| --- | --- |
| InRelease | Preserve the complete OpenPGP clear-signed representation. |
| Release and Release.gpg | Preserve both byte streams and treat the detached signature and its exact Release as one generation. |
| Packages, Sources, Translation, DEP-11, and Contents | Treat canonical paths and compression variants as distinct representations. Check exact stored bytes and advertised size against the corresponding SHA256 or SHA512 Release record under the selected trust mode. |
| by-hash | Respect Acquire-By-Hash and verify the algorithm and digest in the path. Archive authentication still depends on the trusted Release chain. |
| PDiff | Associate indexes and patches with the correct base and target hashes. Use a valid full index when the delta chain cannot be validated and the supported client flow allows fallback. |
| Packages and source artifacts | Derive expected hashes and sizes from the authenticated index chain. A filename or extension alone provides no immutability guarantee. |

## Generations, freshness, and trust

- Scope generation identity to the repository and suite, and bind derived
  expectations to the exact Release version and selected representation.
  Preserve the relationship between detached signatures and their Release.
  A mutable path can change between client requests even when each individual
  response is valid. Without by-hash or explicit snapshot pinning, document
  that transparent delivery cannot guarantee a client-wide snapshot.
- Track HTTP cache freshness separately from signed Date (archive creation
  time) and Valid-Until (archive expiration when present). Conditional
  upstream requests use ETag or Last-Modified for the same representation.
  A 304 updates applicable HTTP metadata only. Validate signed dates according
  to the configured trust policy and client behavior, including future Date
  and absent Valid-Until cases.
- Preserve signatures in transparent mode and leave client APT authentication
  enabled. In a server-verified mode, use established OpenPGP verification with
  repository-scoped configured archive keys. Trust derived hashes only once
  their signed parent and the intervening index are verified. Store local
  SHA-256 content identity separately from a trusted upstream expectation.
- During outages, only serve eligible cached responses under documented policy.
  Keep normal client verification active and never present expired signed
  metadata as fresh. Fail explicitly when required bytes or checks are missing.

## Verify with deterministic archives

Use a local fixture server, fixed archive generations and time, and
test-only public trust material with signed fixture bytes. Exercise both
InRelease and detached signature flows. Verify normal APT update and artifact
fetch, then cover corruption, wrong trust key, metadata expiry after 304,
mutable path rollover, stable by-hash across rollover, mismatched detached
pairs, affected PDiff/index variants, and offline hit/miss behavior. Give
the client an isolated source list, keyring and state directory.

Sources

- [Debian repository format](https://wiki.debian.org/DebianRepository/Format)
- [APT archive authentication](https://manpages.debian.org/unstable/apt/apt-secure.8.en.html)
- [APT source configuration and validity options](https://manpages.debian.org/unstable/apt/sources.list.5.en.html)
