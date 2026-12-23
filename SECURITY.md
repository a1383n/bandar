# Security policy

## Report a vulnerability

[Report a vulnerability privately through GitHub](https://github.com/a1383n/bandar/security/advisories/new).

Keep vulnerability details out of public issues, discussions and pull
requests. Share a minimal reproduction with synthetic data. Include the following details.

- The exact release, image digest or commit and the affected repository type.
- The deployment method, client version and relevant settings.
- Steps to reproduce, expected behavior, observed impact and scope.

Remove credentials, tokens, private URLs, client identifiers and signing
material. Coordinate disclosure with the maintainers in the private report.
Use [support](SUPPORT.md) for ordinary setup and performance questions.

## Version information

Bandar is in beta. Report the exact version from `bandar version` or the
service page. For the moving `dev` image, include its digest or source
commit. See [releases](https://github.com/a1383n/bandar/releases) and the
[release guide](docs/development/RELEASES.md). There is no published
backport schedule.

## Deployment boundaries

- Restrict client access at the network or TLS reverse proxy. Repository
  names and host routes select configured public origins. Keep administration,
  metrics and the cache directory private.
- Preserve APT and [Alpine](docs/alpine.md) signature verification on clients.
  A cache hit or local SHA-256 identifier alone cannot authenticate a package.
- Review [registry download hosts and checksum coverage](docs/registries.md#operation-and-limits)
  for npm and Composer. Keep upstream TLS verification enabled.

See the [deployment and trust model](README.md#cache-and-trust) for
keyrings, outbound proxies and storage limits.
