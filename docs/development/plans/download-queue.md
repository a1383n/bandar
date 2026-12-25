# Download admission

Reduce burst failures for distinct misses and bypass requests within the
[existing lifecycle](../../architecture/overview.md). Preserve independent
waiter cancellation, coalescing, warm hits and bounded shutdown.

1. Measure the current loopback burst, then wire global and repository limits.
2. Queue only blocked work. Bound both depth and wait time, and let other
   repositories use spare capacity. Keep retryable 503 for overload.
3. Test saturation, cancellation, timeout, isolation and defaults, run
   make check and make stress, and repeat the Alpine benchmarks.

Higher limits increase staging and memory pressure. Operators can restore
the previous 8 global and 4 per repository with a zero-length queue.

## Results on 2026-12-25

Compared d6641bb and the working tree on Linux amd64, i5-9600KF,
Go 1.26.12, GOMAXPROCS=4, local disk. A loopback Composer origin returned
small p2 JSON documents with an empty version list after 75 ms. Each client
used a new connection without retries. Both binaries used default limits.

| Concurrent distinct paths | HTTP 200 before / after | 503 before / after | Origin calls before / after | p95 ms before / after |
| --- | --- | --- | --- | --- |
| 12 cold | 4 / 12 | 8 / 0 | 4 / 12 | 84 / 96 |
| 100 cold | 4 / 100 | 96 / 0 | 4 / 100 | 35 / 545 |
| Repeat those 100 | 8 / 100 | 92 / 0 | 4 / 0 | 37 / 49 |

Percentiles include fast refusals. Peak origin concurrency rose from 4 to
16. The old binary had only cached four entries before the repeat.

In make stress (64 KiB, four slots, 1,000 clients), cold and warm shared
paths both served 1,000 with one and zero origin calls respectively.
Their p95 moved from 180 to 193 ms and 101 to 103 ms. Distinct paths
admitted 260 instead of 4, with one upstream call each. 740 were refused
instead of 996. Overall p95 increased from 60 ms to 4.23 s as jobs waited.
No other errors occurred.

Two 100 ms Alpine benchmark runs per revision at 64 KiB measured warm
61–66 vs 64–66 µs (71 allocations, about 41.6 KB each) and forced refresh
548–566 vs 612–777 µs (254–256 allocations, about 91 KB each). At 4 MiB
refresh took 13.1–13.6 vs 12.9–13.2 ms. Short samples do not establish
a speedup. Peak memory and production traffic were not measured.

The race detector caught an unlocked queue inspection in the new test.
After locking it, make check, 50 race runs for cache and gateway, the
Composer burst test and CLI validation of example and local YAML passed.
