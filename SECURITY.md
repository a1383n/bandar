# Security

Use a private report to the repository maintainer for a suspected vulnerability.
Include the affected revision, trust boundary, expected and actual behavior, and
any logs with credentials and sensitive URLs removed. Allow time for investigation
before publishing details.

Bandar serves operator-configured APT origins. Deploy it behind a network
access boundary, keep its data directory private, and preserve APT verification
on every client. See the [deployment and trust model](README.md#cache-and-trust)
for keyrings, upstream networking, and limitations.
