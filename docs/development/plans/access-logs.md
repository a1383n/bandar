# HTTP access log defaults

Enable info-level access logs by default and reuse the gateway's routing
decision for both output formats. Keep explicit opt-out, omit query strings,
client addresses and credentials, and bound request-derived fields.
Check configuration defaults, text and JSON output, disabled logging and
excluded endpoints. Run the Go checks and compare loopback workloads.
Paths can reveal package names. Set `logging.access: false` to opt out.

## Results

Go 1.26.12 passed make check, build, APT e2e and local configuration
validation. Tests cover JSON and text, explicit opt-out, private fields,
oversized paths, custom routes and excluded endpoints.

Compared the previous default with the new default using a temporary Go
overlay enabling JSON output to io.Discard in the integration proxy.
For 100 clients and 64 KiB, cold/warm/distinct p95 was 95/12/9 ms before
and 93/12/6 ms after. Both runs had 1/0/4 upstream requests, 0/0/96
expected 503 refusals and no unexpected errors. In the 100-iteration
64 KiB Alpine benchmark cold allocations rose from 257 to 261 and warm
from 71 to 73. Warm time rose from 68 to 85 microseconds per operation.
Single runs are noisy and exclude log storage and output backpressure.
