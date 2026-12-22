---
name: bandar-release
description: Use for Bandar release automation, versioning, changelogs, release candidates, Git tags, GitHub Releases, GHCR images, binary distribution, and publication recovery.
---

# Bandar release

## Commit and version policy

- Apply the Conventional Commit rules in [AGENTS.md](../../../AGENTS.md).
  Check every proposed subject, including a squash commit subject, against
  the actual change. Use a `BREAKING CHANGE:` footer for incompatible changes
  and explain migration or upgrade impact in the footer or release notes.
- Read [the release guide](../../../docs/development/RELEASES.md),
  [release.config.mjs](../../../release.config.mjs), and
  [CI](../../../.github/workflows/ci.yml) before changing version rules.
  Check the existing remote tags instead of inferring the current version
  from the development binary.
- `master` is the automated beta channel. It starts at `v0.1.0-beta.1`
  and advances after qualifying commits and successful verification and image
  jobs. The analyzer maps breaking changes to minor increments in the series
  zero policy. Documentation-only and routine maintenance commits should
  leave the current version unchanged. Keep `stable` reserved for a separately
  authorized stable release.
- Treat the Git tag as the release version. Keep it aligned with the GitHub
  pre-release, generated `CHANGELOG.md`, exact GHCR image tag, OCI version
  label, and `bandar version`. Let semantic-release generate the changelog
  and its release commit. Keep beta images on exact version tags.

## Verification and publication

- Read [status](../../../docs/development/STATUS.md) and
  [release acceptance](../../../docs/development/ROADMAP.md). Verify config,
  APT client and persisted-data compatibility, migrations, and upgrade
  behavior. Run release-relevant tests, vet, vulnerability scanning, and
  dependency and license review. Report missing checks and release blockers.
- When changing the workflow, exercise first-beta, subsequent-beta, and
  non-releasing commit cases in an isolated Git remote. Verify the generated
  changelog, tag, and publish hook. Build a local image and check readiness
  and the embedded version. The current GHCR workflow targets linux/amd64.
  Verify each added platform before advertising support.
- For binary distribution, record the tagged revision, Go toolchain,
  targets, build inputs, and flags. Generate and verify checksums and prepare
  an SBOM where appropriate. Compare clean rebuilds when claiming
  reproducibility. For container distribution, record the published digest.
- After publication, verify the release commit and tag and check the GitHub
  pre-release and GHCR image with authorized access. Report separately what
  was confirmed and what registry or API permissions prevented checking.
- If a job fails after creating a tag, inspect the release job logs and
  recover the missing artifact from that exact tagged revision. Preserve
  published tags and versions. Obtain authorization before manual publishing
  or pushing changes that can trigger publication.
