---
name: bandar-release
description: Prepare Bandar versions, release candidates, changelogs, binaries, or container images.
---

# Bandar release

- Read [status](../../../docs/development/STATUS.md) and [release acceptance](../../../docs/development/ROADMAP.md).
  Inspect actual build and release automation before proposing tooling. Pick a
  Semantic Versioning increment or prerelease based on compatibility and scope.
- Verify config, APT client and persisted-data compatibility, migrations and
  upgrade behavior. Run release-relevant tests, vet, vulnerability scanning,
  and dependency and license review. Record missing checks or release blockers.
- Build from a recorded revision and Go toolchain with recorded inputs and flags.
  Verify target OS and architectures, including CGO and SQLite constraints when
  applicable. Compare clean rebuild outputs if claiming reproducibility.
  Where supported, build and smoke-test each container platform and record its digest.
- Generate and verify checksums for final artifacts and an SBOM where appropriate.
  Prepare changelog, upgrade instructions, compatibility notes, and known limits.
  Obtain explicit authorization before publishing a release, pushing tags, or
  uploading artifacts.
