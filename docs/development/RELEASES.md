# Automated beta releases

Pushes to `master` run verification and a local Compose smoke test. When both
jobs pass, semantic-release processes Conventional Commits since the previous
release. It creates and commits `CHANGELOG.md`, tags that commit, publishes
the versioned image to GHCR and creates a GitHub pre-release. Node dependencies
are pinned in the release job's lockfile and excluded from the Bandar image.

- The first tag is `v0.1.0-beta.1`. The first run reserves a `stable` branch at
  the repository baseline for the future stable channel. A temporary local
  baseline tag is removed before release tags are pushed.
- A `feat:`, `fix:`, `perf:`, or breaking change can produce a new beta.
  For example, a fix after `v0.1.0-beta.1` creates `v0.1.0-beta.2`.
  A documentation-only commit does not publish a release.
- The [Beta 3 release](BETA.md) published `ghcr.io/a1383n/bandar:0.1.0-beta.3` for linux/amd64.
  The image label and the binary's `bandar version` report the same version.
  Verify the exact tag with an anonymous pull before announcing public access.

For a versioned trial use the corresponding source tag. The default
Compose file enables APT. The [published pilot](https://github.com/a1383n/bandar/blob/v0.1.0-beta.3/docs/development/PILOT.md)
covers all five ecosystems. For standard Compose, save the following as
`compose.release.yaml` alongside `compose.yaml`.

```yaml
services:
  bandar:
    image: ghcr.io/a1383n/bandar:0.1.0-beta.3
```

```sh
docker compose -f compose.yaml -f compose.release.yaml pull
docker compose -f compose.yaml -f compose.release.yaml up --no-build --wait
```

The release job uses the repository's GitHub token to write the changelog
commit, release tag and package. Repository rules must permit those bot writes.
If publication fails after a tag is created, use the failed run's logs and
recover the missing artifact from that exact tag. Keep the same version and
avoid moving the published tag.

## Development image

A push to `dev` runs the same Go, APT and vulnerability checks and Compose
smoke test as `master`. Once the jobs pass, the workflow replaces
`ghcr.io/a1383n/bandar:dev` with the checked Linux amd64 build. Failed checks
leave the previous image available. The image's OCI revision label identifies
the source commit. Publishing from this branch only updates the image tag.

Pull a fresh copy before testing, since the tag moves:

```sh
docker pull ghcr.io/a1383n/bandar:dev
```

To use it with Compose, substitute this image for the versioned image in the
override above and run the same pull and startup commands.
