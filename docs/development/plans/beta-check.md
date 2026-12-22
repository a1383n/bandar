# Short beta check

Exercise loopback compatibility, short load and restart, defensive checks and local
packaging. Keep production configuration untouched. Require signed APT checks,
correct payloads, bounded failures and honest reporting of unavailable platforms.
No publishing. Follow [architecture](../../architecture/overview.md).

## Evidence at 8157abe

- Temporary Nginx 1.28.3 with a test certificate trusted by the test client
  preserved Host and exact bytes for two registry hosts and a signed APT
  InRelease. Separate live APT tests passed on Ubuntu noble and Debian trixie
  (OVH). BuildKit resolved a synthetic image using FROM. An isolated
  containerd 2.4 fetched its manifest, config and layer via ctr content fetch.
  dockerd validated a sample mirror configuration only. No daemon changes.
  Grafana excluded by request.
- Upgraded temporary data from v0.1.0-beta.1 and verified cached reads across
  three restarts with origin errors. The first load run received 503 during
  maintenance. The repeat allowed one Retry-After retry and needed none.
  3,840 loopback reads in about 30 seconds, 16 workers, 8 KiB responses.
  Nine goroutines and eleven descriptors at sample points. RSS rose from
  32 to 39 MiB. Thirty sweeps including startup. This cannot rule out leaks.
  make stress passed at 100 and 1,000 clients.
- Go 1.27.5 vet, race suite excluding dashboard coverage, four seconds of
  route fuzzing, make e2e and the local Go advisory snapshot passed. Online
  Go database returned 403. The amd64 container ran as 65532. Comparing
  installed APK origins with Alpine 3.23 main secfixes flagged six binaries
  from busybox, openssl and zlib. This is version screening only.
- CGO disabled Linux amd64 and arm64 builds and checksum verification passed.
  ARM64 container execution needs another runner. Release automation reviewed
  without triggering publication. No long-duration test or live mirror rollover.

The experimental updated image build was stopped after about 90 seconds
during APK downloads to keep the run short. No Dockerfile change was applied.
Before release update busybox, busybox-binsh, ssl_client, libcrypto3,
libssl3 and zlib and rescan the resulting image. Destination policy tests
cover loopback, mapped IPv4, private, link-local and shared addresses.
Live DNS rebinding and extended outage tests remain open.

## Follow-up verification on dev

- Updated the Dockerfile to request upgrades for all six affected packages.
  Verified signed Alpine v3.23 main packages from a local mirror using the
  same APK index and package signatures. Slow duplicate CDN builds were
  cancelled. Both amd64 and arm64 had busybox, busybox-binsh and ssl_client
  1.37.0-r34, libcrypto3 and libssl3 3.5.10-r0 and zlib 1.4-r0. Comparing
  installed package origins with Alpine main secfixes via apk version gave
  no older versions in 178 comparisons per architecture. This check covers
  known fixes in that snapshot, not every possible vulnerability.
- Both local images ran as UID 65532. Verified gpgv, version, readiness,
  home and metrics including the architecture label. ARM64 used explicit
  QEMU user emulation on amd64, including an emulator-mounted test build
  with APK scripts skipped. No host binfmt changes. Native hardware and the
  unmodified ARM64 packaging path still require the manual arm64-smoke job
  in release-check.yml. This job neither pushes nor publishes.
- An ephemeral Docker daemon in isolated user, mount, PID and loopback-only
  network namespaces used a temporary daemon.json with registry-mirrors
  pointing to Bandar. An unqualified docker pull bandar-mirror-fixture:latest
  retrieved the index reference, manifest, config and layer from a synthetic
  registry through Bandar. The daemon verified the layer and reported digest
  sha256:c6ac44be57a30f103b0a104f5eb69abd0e3a360b6b1405ddc9267be8ed492234.
  External Hub fallback was impossible. This used HTTP loopback and the vfs
  driver. The earlier TLS check was separate.

## Final local rehearsal

Compare dev with beta.1 and simulate integration with master. Reproduce and
fix order-dependent signed index parsing without changing valid archives.
Repeat Go tests, short load, signed APT, binary and container checks. Record
external gates separately. Keep all artifacts local and use the snapshot
rollback procedure in [beta notes](../BETA.md) if needed.

- Base dev 8d3a6a6 plus the local APT fix. A merge-tree check of the committed
  base with master 42a510b was clean. The beta.1 Git note confirms the master
  channel. The installed commit analyzer and version calculator predict
  0.1.0-beta.2. No Go or release lockfile changes since beta.1.
- A regression test first reproduced order-dependent handling of duplicate
  SHA256 records after SHA512 and conflicting sizes. Both section orders
  now pass validation tests, including rejection of malformed digests.
- Go 1.26.12 container tests and vet passed. Host Go 1.27.5 vet, uncached
  race tests, signed archive tests, make e2e and make stress passed.
  Dashboard coverage was skipped. No extended soak.
- Linux CGO_ENABLED=0 builds used Go 1.26.12, -trimpath -buildvcs=false
  and -ldflags="-s -w -X main.version=0.1.0-beta.2". Both versions and
  SHA256 checks passed (ARM64 via QEMU). Local checksums before publication:
  - amd64 b4bf66ad98bb7185cca9e11dcbdd74dd6a10f730cc6a17e3709ba44bf3329907
  - arm64 86f0fc459849991204456942820a1dea4db603f26bce33f36351e54efe73e316
- Original Dockerfile, host network and build CA secret, amd64 image ID
  sha256:0ce8000078ca16f4f836c521ad11d7e71203eee7c94114f5b617ba8c13fc0a8f.
  The embedded binary matched the amd64 checksum. Isolated Compose readiness,
  version page, UID 65532, gpgv 2.4.9 and metrics passed. No older versions
  in 178 Alpine main secfix comparisons against the earlier snapshot.
- govulncheck v1.9.0 reported no findings for source or either binary using
  4,999 local OSV records (golang/vulndb f764e30). Live lookup returned 403.
  The Actions API returned 404 without authenticated access. Verify CI and
  online scanning on the final revision and run release-check.yml on dev
  for native ARM64 before claiming native coverage. No publication.
