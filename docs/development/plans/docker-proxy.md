# Read-only Docker proxy

Scope one optional public registry at /v2/ alongside APT. Follow
[ADR 1](../../adr/0001-architecture.md) and reuse bounded fills and verified
publication. No uploads, credentials or schema changes.

1. Validate configuration and paths, separate cache identities.
2. Wire fixed manifest negotiation, anonymous Hub auth and constrained redirects.
3. Test pulls, corruption, repeat reads and write rejection. Run Go tests,
   race, vet and build. Document deployment and limitations.

Acceptance requires exact verified bytes, no cache poisoning on failure and
unchanged APT behavior. Disable by removing the Docker entry. External Hub
compatibility requires a separate live smoke test.

## Results

Steps 1–3 completed locally with Go 1.27.5. Tests, race tests, vet and the
CLI build passed. Docker Engine 29.10.2 pulled a synthetic one-layer OCI
image through the binary from a loopback fixture. The Docker Hub /v2/ probe
returned HTTP 403. Live Hub token and CDN behavior remain unverified.
Token reuse and host routing followed in the [combined preview](proxy-preview.md).
Private access, client-specific Accept negotiation and complete registry JSON
error mapping remain outside this preview.
