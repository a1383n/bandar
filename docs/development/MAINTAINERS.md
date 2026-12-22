# Maintainer checklist

Use this checklist when opening the repository to contributors and before
publishing a beta. The items below describe checks to perform. Repository
files alone cannot enable account or organization settings.

## Before public access

- Review tracked files, Git history, CI logs and existing packages for secrets,
  private endpoints and material without redistribution rights. Revoke exposed
  credentials before publication. Verify third-party notices for shipped artifacts.
- Confirm the default branch is `dev`. Enable Issues and check the bug and
  feature forms, blank questions and support links from a contributor account.
- Enable private vulnerability reporting and test the link in
  [SECURITY.md](../../SECURITY.md). Provide a monitored private contact if
  unavailable. Confirm a separate route for conduct concerns.
- Review Actions permissions, untrusted fork approvals and package visibility.
  Ensure fork pull requests receive no publishing credentials. Enable dependency
  alerts and secret scanning where available.
- Consider requiring pull requests and the CI verification and image jobs on
  protected branches. Check how rules on `master` affect the release workflow's
  changelog commit and tag creation before enforcing them.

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
