# One configuration for installation

Use one tracked example and a read-only local copy. Preserve the existing
Compose service, storage volume and CLI contract described in the
[architecture](../../architecture/overview.md). Migrate examples, image,
tests and CI together. Check missing and invalid files, a valid local build,
release-mode startup, restart and backup recovery in isolated projects.
Keep operator files outside Git and the build context.

Local checks passed for the starter file, invalid-key rejection, Docker
build, CLI tests and vet. Missing configuration stopped startup. Docker
Desktop also created an empty host directory in that failure case.
The Beta 3 tag build served Debian metadata from a restored volume and
the digest matched the original response. Pulling the published digest
required GHCR authorization. Remote TLS ingress remains a site check.
