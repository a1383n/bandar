# Roadmap

Bandar focuses on read-only repositories for shared build and installation
traffic. [Status](STATUS.md) records implemented behavior. The priorities
below describe work to validate before wider deployment.

## 1. Measure repeated builds

- Compare direct access, cold fills, warm installs and expired metadata with
  the [same client workload](../performance.md). Report p95 and p99 latency,
  successful bytes per second, upstream traffic, errors and resident memory.
- Run a mixed workload with many small metadata requests alongside large
  OCI layers. Track refused work per repository and time until recovery.
- Observe storage growth and cleanup over a complete retention cycle.
  Verify that a busy instance can reclaim space after load subsides.

## 2. Verify client compatibility

| Repository | Next evidence |
| --- | --- |
| APT | Observe a real mirror rollover with signed metadata and by-hash requests. |
| Alpine | Repeat signed installs and upgrades on native ARM64 and additional mirrors. |
| Docker / OCI | Pull a complete multi-platform image from Docker Hub and verify layer digests on repeat pulls. |
| npm | Replay real lockfiles across npm, Yarn Classic, pnpm and Bun with empty client caches. |
| Composer 2 | Test large dependency trees and record direct source fallbacks and archive hosts. |

## 3. Prove recovery and upgrades

Exercise interrupted writes, storage exhaustion and shared-blob cleanup
under load. Reopen a stopped cache after each supported upgrade, verify
known artifacts and rehearse rollback from a matching snapshot. Check
[release artifacts](RELEASES.md), image version, licenses and vulnerability
scan results for each advertised platform.

## Scope of future adapters

Evaluate candidates such as PyPI, Maven, Go Modules, NuGet and RPM
independently. Require a concrete client workload, routing and freshness
rules, a trust model and tests for corrupt content and unavailable origins.
These are candidates only. Hosted publishing, arbitrary URL forwarding
and a distributed storage cluster are outside the current scope.
