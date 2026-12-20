# Project status

## Development preview

The CLI serves configured APT repositories. Unit and integration tests verify
filesystem publication, SQLite persistence, concurrent miss coalescing, HTTP
range and HEAD responses, repository path and redirect restrictions, revalidation,
negative caching, and shared blob retention. The local APT client test exercises
signed metadata, update, package download, and repeat download with the origin
offline. The binary reports `0.1.0-dev`.

## Release gaps

- Signed Release and selected canonical index verification are implemented with
  a configured binary keyring and `gpgv`. The client still verifies package
  checksums. There is no package-to-index catalog, full PDiff chain validation,
  or client session snapshot across mutable paths. Live Ubuntu and Debian
  compatibility and mirror-rollover coverage need separate verification.
- Unclassified resources use a size-limited bypass and require a known upstream length.
  Authenticated origins, outbound proxies, and background revalidation are
  outside the supported configuration.
- Sweeps require quiescence. Sustained activity can defer GC. The capacity
  limit covers blobs and staged writes. SQLite files and verifier scratch
  files are outside that accounting. Crash and disk-full fault injection,
  schema upgrade from v1, and busy-service GC need broader tests.
- Docker deployment and multi-platform image workflow are unverified on this
  host because the Docker mirror timed out downloading a pinned builder layer.
  The vulnerability checker built, but its advisory endpoint returned HTTP 403.
  No image or release has been published.

## Latest verification

Formatting, vet, unit and integration tests, and race detection passed. The
integration suite exercised 52.2% of statements across internal packages under
the coverage command. The separately enabled APT end-to-end test passed.
CGO-disabled Linux amd64 and arm64 builds succeeded. The amd64 CLI validated
the example config, and Docker Compose validated its configuration.

## Measurements

On linux/amd64, Intel Core i7-8700K, Go 1.26.8, a temporary local storage
directory and loopback fixtures, the 200 ms benchmark runs measured:

| Workload | Result |
| --- | --- |
| Warm HTTP cache hit, 8-byte response, recorder | 71.9 µs/op, 9.1 KB/op, 66 allocs/op |
| SQLite metadata lookup | 50.0 µs/op |
| Blob publication, 1 MiB and 16 MiB | 421 and 400 MB/s, approximately 35 KB allocated per operation |
| SHA-256, 1 MiB | 449 MB/s |

One empty-database startup took 344 ms from process launch to the listening log.
Idle process RSS after one second was 117,340 KiB. An interpreter experiment
reduced startup to 95 ms and RSS to 59,948 KiB while increasing the warm hit to
729 µs/op. The compiled runtime was retained. The idle memory target remains
open. These measurements do not establish production throughput or image size.

## Next release task

Verify real archive compatibility and add repeatable failure and rollover tests.
Run image and vulnerability checks from a network that can reach their
registries, then evaluate the SQLite runtime against memory and throughput goals.
