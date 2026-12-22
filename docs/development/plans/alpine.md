# Alpine proxy

Serve apk indexes and archives via the existing path gateway and streaming
cache. Keep package trust at the client. No Raw routes, server keyring,
new dependency, schema migration or implicit repository activation.

1. Establish baseline tests and document the [decision](../../adr/0007-alpine.md).
2. Validate explicit Alpine configuration and separate its cache identity.
3. Classify apk indexes and packages, reject other paths.
4. Exercise revalidation, coalescing, partial transfers and restart.
5. Exercise signed update, install and upgrade using disposable apk clients.
6. Measure cache hits and allocations with different object sizes.
7. Document configuration and record build, vet, race and regression results.

Acceptance requires unchanged bytes, no expired fallback, no repeated origin
download on a warm install, and client rejection of corrupt data.
Restore original client URLs before removing the repository for rollback.
See [status](../STATUS.md) for evidence and outstanding checks.

## Verification notes

The public CDN returned Vary on Origin. The Alpine transport fixes that
request dimension to absent and leaves other variants subject to the normal
checks. A second live install exposed Age values above 24 hours on package
responses without explicit freshness directives. The local package lifetime
starts on receipt in that case. Index age remains subject to normal checks.

Both live client versions and the isolated signed v3 fixture passed. The
first APT regression run failed to observe startup under concurrent builds.
Two isolated reruns passed without changing the startup timeout. Native
ARM64 and sustained production load remain unverified.
