# Monitoring Bandar

The **Bandar · Repository Proxy and Cache** dashboard covers all configured
repositories. Bandar exports Prometheus text at `/metrics`. The endpoint includes repository
names and runtime details. Restrict it to the monitoring network. No Grafana
or Prometheus process is required to run the proxy.

1. Add the scrape job from [prometheus.yml](prometheus.yml) to Prometheus.
   The example targets the Compose host. Use `bandar:8080` on the same
   Docker network or `127.0.0.1:18088` for the standalone preview.
2. Check `up{job="bandar"}` in Prometheus. It should equal 1.
3. Configure a Prometheus data source in Grafana. Import [bandar.json](bandar.json)
   using the dashboard import screen. Select the data source in the
   Prometheus dropdown, then select instances and repositories.
4. Allow at least two scrapes for rates. Use an instance-specific view when
   comparing storage limits. Repository selection affects labeled panels
   only. The overview always uses instance totals.

The 39 panels cover 54 metric families. Use `curl -fsS http://127.0.0.1:8088/metrics`
to inspect HELP, TYPE and current samples. Counters reset on restart.
P50, P95 and P99 are histogram estimates. Missing traffic can leave panels
empty. HTTP includes probes and scrapes. Open connections include keep-alive.
Methods outside GET, HEAD and POST are grouped under OTHER.

## Reading the graphs

- Cache hits include negative hits. Misses include joined requests, repairs
  and explicit refresh. Bypass is counted separately. A range hit counts
  only bytes actually written. Estimated bandwidth saved counts bytes served
  on hits and stale fallback, excluding coalescing and successful 304 reuse.
  Downloaded bytes measure published payloads, excluding bypass, incomplete
  transfers and protocol overhead.
- `bandar_repository_upstream_body_bytes_total` counts bytes read from engine
  response bodies before decompression, excluding headers, framing, internal
  redirects and token exchanges. `bandar_repository_compression_saved_bytes_total`
  reports positive decoded minus encoded bytes on successful fills.
  `bandar_repository_revalidated_bytes_total` estimates avoided body bytes
  using the last measured encoded size on an accepted 304. Cached downstream
  bytes include rendered metadata and have a different basis.
- Upstream measurements cover engine attempts through response headers.
  Redirects and token exchanges can happen within one attempt. Timeouts
  during body streaming are outside this measurement. Last success counts
  2xx and 3xx. Passive health is absent before the first attempt, then 0 for
  transport errors, 401, 403, 429 or 5xx and 1 otherwise. A 404 indicates a
  reachable origin. An idle origin can retain an old result. Token misses
  count eligible HTTPS lookups even when no challenge follows.
- Storage usage includes staging reservations. Capacity applies to blobs.
  Available disk space reflects the filesystem. Every 30 seconds a bounded
  SQLite query counts retained positive mappings, including expired mappings.
  Two references to one file count twice in logical size. Deduplication savings
  subtract unique referenced bytes from logical bytes across all identities.
  Old identities can remain until GC. A failed inventory keeps the previous
  snapshot. Check inventory age. Reclaimed bytes are the net reduction after
  successful exclusive sweeps.
- CPU is shown in cores. Resident memory uses Linux procfs. Build identity
  includes the binary version, Go toolchain and target OS/architecture.

## Workload queries

Use a single instance when comparing two builds. The first query shows
estimated bytes served from fresh or stale cache entries per second.

```promql
sum by (instance, repository) (rate(bandar_repository_cache_served_bytes_total[5m]))
```

For the fraction of fresh lookups among hits and misses, use the same
time window for both counters. No lookups means the ratio is undefined.

```promql
sum by (instance, repository) (rate(bandar_repository_hits_total[5m]))
/
sum by (instance, repository) (rate({__name__=~"bandar_repository_(hits|misses)_total"}[5m]))
```

Handler p95 in seconds includes response delivery. The upstream histogram
stops at headers. Subtracting these percentiles cannot isolate disk time.

```promql
histogram_quantile(0.95, sum by (instance, le) (rate(bandar_http_request_duration_seconds_bucket[5m])))
```

Compare `increase(bandar_coalesced_total[5m])` with upstream attempts
during a burst. Published bytes omit failed and bypassed transfers. See
[the workload procedure](../docs/performance.md) for controlled comparisons.
