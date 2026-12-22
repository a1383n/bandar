# Roadmap

Bandar aims to deliver Debian and Ubuntu packages through a small, reliable
proxy cache that operators can deploy as one binary. See [status](STATUS.md)
for implemented behavior.

## First release goals

1. Verify the filesystem blob store and define publication, durability, and
   reader lifetime guarantees. Implement the SQLite index and recovery policy.
2. Add configured repository routing, a bounded upstream HTTP client, and
   streaming cache orchestration with conditional revalidation.
3. Implement APT classification, byte-preserving signed metadata delivery,
   generation-aware integrity, and explicit freshness and outage behavior.
4. Verify Debian and Ubuntu client compatibility, document configuration and
   known limitations, and produce release artifacts.

## MVP acceptance

- APT clients update and install against deterministic Debian and Ubuntu-shaped
  fixtures with normal signature verification enabled.
- Cache hits, misses, revalidation, mirror rollovers, digest mismatches, and
  upstream outages have documented, tested outcomes.
- Interrupted writes, concurrent requests, and recovery preserve integrity.
- Repository isolation, outbound request restrictions, and resource limits have
  verification evidence. Required offline behavior and trust mode are documented.
- Operators can build, configure, run, and upgrade a single binary with local
  storage. Release documentation records compatibility and operational limits.

## Later work

Extend [Alpine](../alpine.md) verification to native ARM64 and additional
mirror configurations. Keep client signature verification enabled.

Validate the [Docker proxy preview](plans/docker-proxy.md) against Docker Hub.
Expand [npm and Composer preview](../registries.md) coverage with real project
lockfile migrations and large dependency trees. Evaluate PyPI, Maven, Go Modules, NuGet, and RPM
independently after APT validation. Each adapter needs its own consistency and
trust assessment.

## Non-goals

Full Nexus parity, hosted registries, distributed caching, mandatory external
services, and speculative protocol implementations are outside the MVP.
