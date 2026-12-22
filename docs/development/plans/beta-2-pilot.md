# Beta 2 pilot

Prepare the dev working tree for an isolated field trial. Follow the
[release procedure](../RELEASES.md) and [architecture](../../architecture/overview.md).
Keep public access and publication disabled during verification.

1. Check release ancestry, runtime limits, dependency integrity and licenses.
2. Exercise registry and Alpine cache boundaries with regression tests.
3. Build versioned Linux artifacts, verify checksums, test a separate volume
   and rehearse a beta.1 upgrade without touching operator data.
4. Record evidence, known gaps and rollback in [beta notes](../BETA.md).

Acceptance requires a healthy isolated service, correct version, a warm
cache across restart, standard project checks and documented scan results.
Treat a working-tree build separately from the release built by master CI.
Rollback by restoring the prior configuration and its matching volume.

## Local results

Working tree based on a16077a, Go 1.26.12, candidate 0.1.0-beta.2-rc.1.
Module verification, vet, unit, race, integration, APT end-to-end,
signed apk v3 and stress checks passed. The 1,000 distinct request
burst returned 991 busy responses under bounded admission. This is a
backpressure test, not a throughput guarantee.

Online govulncheck v1.9.0 reported no vulnerabilities for the source
and both Linux binaries. The release tooling audit reported zero findings.
All seven public probes returned 200. npm served a hit after restart.
An isolated beta.1 cache survived upgrade and snapshot restore.
ARM64 health and metrics were checked under emulation. Native ARM64,
remote CI, sustained workload and site-specific TLS routing remain open.
