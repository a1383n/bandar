# Repository host and path routing

- Scope: add optional path prefixes and host matching at the gateway. Keep
  cache identities, protocol-relative paths and existing registry aliases.
- Steps: validate mounts and overlaps at load time, wire them into request
  selection, test isolation and registry links, then document deployment.
- Acceptance: one domain serves multiple paths, conflicting routes fail
  validation, reserved endpoints remain local and existing clients work.
  Run tests, race checks, vet, build and compare 64 KiB loopback workloads.
- Risk: a changed prefix invalidates old client URLs. Restore the previous
  configuration to roll back. No on-disk migration is required.

## Results

Go 1.26.12 build, vet, tests and race checks passed. The 64 KiB loopback
burst (100 clients) before and after the change had no unexpected errors.
Cold and warm runs served all clients with one and zero upstream requests
respectively. Distinct requests completed four fills and refused 96 with
503 in both runs. Observed p95 in milliseconds before and after was
196/122 cold, 50/21 warm and 18/9 distinct. Single runs are noisy.
The 100-iteration Alpine benchmark used 258/258 allocations per cold
request and 72/71 per warm request. These measurements cover the default
route. Custom mounts were tested for correctness with loopback origins.
No public deployment was exercised.
