# Maintainer checklist

## Before public access

- Review tracked files, Git history, commit email addresses, Actions logs,
  issues, pull requests and packages for sensitive data. Revoke exposed
  credentials before publication. Verify third-party notices for shipped artifacts.
- Confirm `dev` as the default branch. Publish the current README, community
  policies and issue forms on that branch. Keep published release tags intact.
- Review Actions permissions and fork approvals. Keep the default workflow
  token read-only. Restrict publishing credentials to trusted branch pushes.
- Review branch protections for `dev` and `master`. Keep the release bot's
  changelog commit and tag creation compatible with the rules.

## Public launch checks

- Enable private vulnerability reporting under GitHub Advanced Security.
  Test the [private report form](https://github.com/a1383n/bandar/security/advisories/new)
  from a contributor account without submitting a report.
- Enable dependency alerts, secret scanning and push protection. Review
  existing findings and assign notification owners.
- Check Issues, bug and feature forms, blank questions, the [support guide](../../SUPPORT.md)
  and the [conduct reporting route](../../CODE_OF_CONDUCT.md).
- Set the GHCR package visibility to public. From a clean Docker configuration,
  pull the exact [release image](RELEASES.md) and compare the version and
  digest with the [release record](STATUS.md#release-baseline).
- Confirm anonymous access to the source, license and GitHub pre-release.

## Triage and review

1. Redirect sensitive reports to private channels. Avoid repeating disclosed data.
2. For ordinary bugs, confirm the revision, operating environment and minimal
   reproduction. Link duplicates and document the resolution on the original issue.
3. Compare proposals with the [roadmap](ROADMAP.md). Review changes against the
   [standards](STANDARDS.md), including upgrade behavior and failure handling.
4. Review weekly dependency proposals for Go, Actions, Docker and release tooling.
   Check pinned revisions, lockfile changes and license impact. Keep the Go builder
   compatible with `go.mod`. Check CI before merging.

## Publication

A push to `dev` can publish the development image. A push to `master` can
publish a beta. Review the [release procedure](RELEASES.md), [status](STATUS.md)
and [beta notes](BETA.md) first. Confirm the intended commit, target platform,
package visibility and rollback image. Verify the published image from a clean
checkout and record its digest and any remaining limitations.
