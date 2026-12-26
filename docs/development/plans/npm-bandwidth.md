# npm metadata bandwidth

Keep the full and install representations isolated, request bounded gzip on npm
metadata, preserve freshness constraints through 304, and share metadata fills
before admitting archive downloads. Follow [registry trust](../../adr/0006-registry-links.md).
Add opt-in TTL growth and per-repository body counters. Verify validators,
gzip limits, offline behavior, cold and concurrent archive requests, npm CLI,
race tests and vet. Preserve old cache keys for full documents and archives.

## Results

Go 1.27.5 passed tests, vet, race tests, example validation and the synthetic
npm CLI fixture. Eight archive requests across two versions and one repository
slot used one conditional check, one 304 and two archive downloads. Truncated
gzip and inflated payloads above a configured cap failed without publication.

One live cold probe of next through a disposable local proxy returned 200 for
both formats. The full response measured 31,762,545 decoded bytes and
2,417,874 upstream body bytes. The install response measured 25,869,645 and
2,060,959 respectively. These figures exclude HTTP headers and client-side
rendering. Origin updates and compression settings change the result.

Loopback regression check against 0697832 with GOMAXPROCS=2, Linux amd64,
64 KiB, tmpfs, pooled HTTP, 1000 concurrent requests and a 75 ms origin.
Single-run p95 observations in milliseconds follow.

| Phase | Before | After | OK / busy / upstream on both |
| --- | ---: | ---: | ---: |
| Shared cold | 230 | 251 | 1000 / 0 / 1 |
| Warm | 142 | 134 | 1000 / 0 / 0 |
| Distinct cold | 4103 | 4092 | 260 / 740 / 260 |

No other errors. The 200 ms Alpine 64 KiB benchmark used 54 allocations on
warm hits and 221 on forced refresh on both revisions. Warm time changed
from 72.1 to 72.4 µs, refresh from 672 to 643 µs. No production performance
claim or peak RSS measurement. Gzip reduces upstream transfer, while parsing
and rendering still process the expanded JSON.
