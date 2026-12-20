---
name: bandar-performance
description: Investigate Bandar latency, throughput, memory, CPU, disk, HTTP reuse, SQLite contention, or concurrency.
---

# Bandar performance

1. Define the symptom and workload. Record toolchain, hardware, payload sizes,
   concurrency, cache state, connection reuse, and storage conditions.
2. Establish repeated baselines with Go benchmarks and allocation counts.
   Compare cold misses, warm hits, and streaming throughput as relevant.
3. Identify the bottleneck using pprof CPU, heap/allocations, goroutine, mutex,
   or block profiles. Measure process RSS separately from heap usage. Measure
   disk I/O, SQLite writer contention, and upstream connections where applicable.
4. Make a targeted change. For request coalescing, validate key isolation,
   waiter cancellation, and error handling.
5. Repeat comparable measurements, document method and observed variance,
   and verify integrity, consistency, and resource limits using [standards](../../../docs/development/STANDARDS.md).

Engineering goals are approximately 30 MB idle RSS, 25 MB container image, and
1 second startup or less, with memory bounded independently of artifact size.
State units and measurement method. Report missing measurements explicitly.
