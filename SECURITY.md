# Security

## Report a vulnerability

Use [GitHub private vulnerability reporting](https://github.com/a1383n/bandar/security/advisories/new)
if enabled. Otherwise, check the [maintainer profile](https://github.com/a1383n)
for a private contact method. If none is available, open a blank issue asking
only for a private contact channel. Keep technical details, affected endpoints
and logs out of public issues, discussions and pull requests.

Include the affected release or commit, installation method, required
configuration, expected behavior, observed impact and a minimal reproduction
using synthetic data. Remove credentials, tokens, private URLs, client
identifiers and archive signing material. Allow time for investigation and
coordinate disclosure with the maintainer.

## Version information

Include the image digest or commit when using the moving `dev` tag.
For a beta, include its exact version. See the [release guide](docs/development/RELEASES.md)
and [changelog](CHANGELOG.md). There is no published backport schedule.

## Deployment boundaries

Bandar serves configured APT and [Alpine](docs/alpine.md) origins and optional public Docker, npm and
Composer registries. See [registry boundaries](docs/registries.md#operation-and-limits)
for external archive hosts and checksum coverage.
Alpine clients authenticate the original bytes. Keep trusted apk keys and
signature checks enabled even for cache hits.
Keep proxy and metrics endpoints behind a network
access boundary, keep its data directory private, and preserve APT verification
on every client. See the [deployment and trust model](README.md#cache-and-trust)
for keyrings, upstream networking, and limitations.
