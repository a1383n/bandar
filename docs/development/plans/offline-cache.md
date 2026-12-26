# Offline cache and download-aware retention

- Objective: serve previous eligible responses during outages and retain popular artifacts.
- Constraints: preserve signed deadlines, cache directives, isolation, blob verification and exclusive GC from the [architecture](../../architecture/overview.md).
- Steps: separate freshness from offline eligibility, add network-free operation, record complete downloads, update pruning, test and document.
- Acceptance: restart without upstream and retrieve warmed metadata and archive. Deny expired signatures, restrictive directives and missing content. Test popularity thresholds and replacement. Run Go tests, race tests and vet.
- Risks: stale package lists, disk pressure and SQLite write cost. Disable with zero grace and normal online operation.

## Results

Go 1.27.5 passed the full test suite, race detector, vet and example config
validation. Go 1.26.12 download returned HTTP 403. A local npm CLI rehearsal
installed a synthetic package with max-age zero, restarted Bandar and repeated
with a stopped origin, then with offline_only enabled. Each run used a new
project and npm cache. Both offline installs served metadata and tarball as
stale. Other package managers were not exercised end to end for this change.

One loopback TestProxyBurst per revision, 64 KiB, GOMAXPROCS=2, Linux amd64,
temporary storage on tmpfs, pooled HTTP, 1000 simultaneous clients. Values
are observations, not production capacity or statistical speedups.

| Phase | p95 at 7652d65 | p95 with batching | OK / busy / upstream on both |
| --- | ---: | ---: | ---: |
| Shared cold | 259 ms | 253 ms | 1000 / 0 / 1 |
| Warm | 160 ms | 156 ms | 1000 / 0 / 0 |
| Distinct cold | 4.22 s | 4.23 s | 260 / 740 / 260 |

No other errors. Individual SQLite writes gave 319 ms warm p95. In a 200 ms
Alpine 64 KiB benchmark, warm hits went from 67 to 75 µs and 54 to 54
allocations per operation. Forced refresh went from 611 to 821 µs and 219
to 221 allocations. Peak RSS and physical disk sync latency were not measured.
