# Automated beta releases

Run semantic-release after both CI jobs pass on master. Start with
v0.1.0-beta.1 using a temporary runner-only baseline. Generate and commit the
changelog, create the Git tag and pre-release, and push a versioned amd64
image with the version baked into the binary. Serialize release jobs and
ignore superseded branch revisions. Keep the stable channel for a separate
release decision.

## Verification

An isolated Git remote verified the first beta, a second beta after a fix,
and skipped publication after a documentation-only commit. The run checked
that the first beta tag contains CHANGELOG.md and that both beta tags reach
the Docker publish hook. A local amd64 Docker build reported
0.1.0-beta.1 from its binary. The dependency audit and Go checks passed.
