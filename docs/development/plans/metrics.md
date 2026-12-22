# Observability

Preserve existing series and single-binary deployment. Instrument HTTP,
repository, upstream, storage and process activity. Use bounded labels and
cached inventory. Validate exposition and dashboard coverage with tests,
build and race checks. No publication. See [architecture](../../architecture/overview.md).

Completed 51 metric families, 39 dashboard panels and a sample scrape job.
A temporary Prometheus 2.53.5 instance scraped a local development binary
(up=1) and evaluated all 62 panel queries with variables expanded. The
dashboard coverage test checks exported names against the JSON. Grafana UI
rendering was not tested. Go 1.27.5 make check, make e2e and make stress passed.
Storage inventory uses a two-second query deadline and the shared SQLite
connection. Large databases may delay foreground work during inventory.
