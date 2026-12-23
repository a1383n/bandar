# Getting help with Bandar

For a suspected vulnerability, follow the [private reporting instructions](SECURITY.md).
For conduct concerns, see the [code of conduct](CODE_OF_CONDUCT.md).

## Find the right guide

| Question | Start here |
| --- | --- |
| Is the proxy working? | [Probe your repository](docs/README.md#try-all-five-repository-types) twice and compare the access logs. |
| Which APT URL should I change? | [Client configuration](README.md#configure-apt-clients) and [sample repositories](bandar.example.yaml) |
| How do I enable all five types? | [Repository examples](bandar.example.yaml) and [client guides](README.md#supported-repositories) |
| How do I measure caching benefits? | [Workload guide](docs/performance.md) and [Prometheus queries](monitoring/README.md#workload-queries) |
| Can I use multiple registries? | [Docker preview and routing](docs/development/PROXY_PREVIEW.md) |
| Why is the cache full? | [Storage limits](README.md#cache-and-trust) and [monitoring](monitoring/README.md) |
| Is a feature available yet? | [Project status](docs/development/STATUS.md) and [roadmap](docs/development/ROADMAP.md) |

## Ask the community

[Search existing issues](https://github.com/a1383n/bandar/issues?q=is%3Aissue)
including closed reports. For a new question, [open an issue](https://github.com/a1383n/bandar/issues/new/choose).
For a usage question, select a blank issue and describe your goal, what
you tried and where you got stuck.

Include the running version from `/`, the installation method, client version
and a short, sanitized example. Replace private hostnames with `example.org`
consistently so routing remains understandable. Remove proxy credentials,
tokens, signed URLs and personal data. Avoid uploading full configuration
dumps, environment variables or cache databases.
