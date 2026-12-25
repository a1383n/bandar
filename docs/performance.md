# Measuring repository performance

Start with two questions. How long does a clean client wait for a build?
How much traffic reaches the origin when other clients repeat it?
A high request hit rate can hide a single large layer fetched on every build.

## Reproduce the local baseline

Run from the repository root with Go and GNU Make. Use the same CPU quota,
storage, Go version and payloads on both revisions. Capture the commit,
container limits and free disk space. Keep the fixture traffic isolated.

```sh
git rev-parse HEAD
go version
go test -run='^$' -bench=. -benchmem -benchtime=300ms -count=3 ./tests/integration
make stress
```

Local reference from `10dd574`, Linux amd64, Go 1.26.12, Docker with two
logical CPUs on an Intel Core i5-9600KF. Values are medians of three Go
benchmark runs, each targeting 300 ms. B/op measures allocated bytes.

| Workload | Time/op | B/op | Allocations/op |
| --- | ---: | ---: | ---: |
| Alpine 64 KiB, forced refresh | 4.84 ms | 91,287 | 256 |
| Alpine 64 KiB, warm | 118 µs | 41,630 | 72 |
| Alpine 4 MiB, forced refresh | 35.50 ms | 97,921 | 269 |
| Alpine 4 MiB, warm | 906 µs | 41,623 | 72 |
| APT 8-byte warm response | 106 µs | 9,442 | 78 |
| Render one npm archive link | 7.33 µs | 3,481 | 54 |

[Alpine](../tests/integration/alpine_test.go) uses the same path with
`max-age=0` for repeated upstream fetches and a discard writer for output.
The [APT fixture](../tests/integration/proxy_test.go) uses a recorder.
[Registry rendering](../tests/integration/registry_test.go) times a JSON
transformation alone. These results exclude real client networks. Do not
derive network capacity, peak memory or request percentiles from this table.

## Concurrent requests

Before [download queueing](development/plans/download-queue.md), one
`make stress` run on the same host used a 64 KiB response, an
artificial 75 ms origin delay and a local HTTP listener. Each row started
1,000 requests together. Every successful response matched the fixture.

| Paths | HTTP 200 | HTTP 503 | Origin fetches |
| --- | ---: | ---: | ---: |
| One cold path | 1,000 | 0 | 1 |
| Same path, warm | 1,000 | 0 | 0 |
| Distinct cold paths | 4 | 996 | 4 |

The fixture returns identical bytes even for distinct paths. They share
disk space after publication but require separate fetches. Busy responses
included `Retry-After: 1`. The admitted count depends on timing and fixture
limits. Use this test to check overload behavior, not to size a production host.

## Test a real workload

1. Start a [separate pilot](development/PILOT.md) with an empty volume.
   Save the client versions, lockfile, architecture and selected artifacts.
   Record a direct baseline and verify the resulting versions and digests.
2. Run the same install through Bandar. Record elapsed time, HTTP errors,
   CPU, resident memory, disk growth and upstream payload bytes.
3. Repeat with a **fresh client cache** and the **same Bandar volume**.
   Confirm that requests reached Bandar. Retest after metadata expiry.
   Separate search, revalidation and cacheable archive transfers.
4. Send concurrent requests for one cold artifact, then distinct artifacts.
   Count upstream fetches, shared fills, completions, 503s and retries.
   The [burst test](../tests/integration/stress_test.go) exercises these
   paths at 100 and 1,000 requests. Fast rejection can lower measured latency.
5. Restart the isolated service. Repeat the warm run. With a controlled
   upstream unavailable, check fresh hits, expired metadata and cold misses
   separately. Keep signature and checksum checks enabled throughout.

## Interpret the results

Use the [monitoring queries](../monitoring/README.md#workload-queries).
Measure actual network savings at the origin or egress proxy. Report p50,
p95 and p99 with sample size, error count and successful bytes per second.

| Observation | Check first |
| --- | --- |
| Warm installs still contact the origin | Check lockfile URLs, metadata lifetime, bypasses and the client's selected platform. |
| Many shared fills but slow completion | Inspect origin delay, object size, verification and disk sync time. Waiters share the slow download. |
| Distinct downloads return 503 | Inspect admission limits, storage reservations and sweep activity. Honor Retry-After. |
| Disk grows while requests stay fast | Compare physical blobs, logical mappings, SQLite size, staging and time since a successful sweep. |

Change one limit at a time. Raising `downloads` also increases concurrent
disk writes and upstream load. Keep headroom outside `max_storage_bytes`
for SQLite, logs and other filesystem users. Reject a speedup that changes
artifact bytes, bypasses trust checks or hides failures.
