# Contributing to Bandar

Documentation fixes, reproducible bug reports, tests and code changes are
welcome. Follow the [code of conduct](CODE_OF_CONDUCT.md). For setup questions
see [support](SUPPORT.md). Report suspected vulnerabilities [privately](SECURITY.md).

## Choose a change

Search [open issues](https://github.com/a1383n/bandar/issues) and check the
[roadmap](docs/development/ROADMAP.md). For a new protocol, storage format
or trust decision, discuss a concrete use case before investing in implementation.
Small corrections can go straight to a pull request.

## Set up a checkout

Fork Bandar on GitHub. From a POSIX shell, replace YOUR-USERNAME with your
account name. Use Linux for the full verification suite.

```sh
git clone https://github.com/YOUR-USERNAME/bandar.git
cd bandar
git remote add upstream https://github.com/a1383n/bandar.git
git fetch upstream dev
git switch -c fix/describe-the-change upstream/dev
```

For documentation, preview the Markdown and check changed links and commands.
For Go changes, install the toolchain specified in [go.mod](go.mod), GNU Make
and a C compiler for race detection. From the repository root, run

```sh
go version
make build
go test ./internal/cache
make check
```

The focused test above is an example. Substitute the package you changed.
The first build may download modules. The default tests use local fixtures.

## Verify the change

| Area | Additional checks |
| --- | --- |
| Request routing, cache or storage | Run `make integration`. Exercise failures, cancellation and restart where relevant. |
| Repository adapters | Test fresh and expired entries, destination rules, incorrect bytes and a real client where possible. See [Alpine](docs/alpine.md) and [registry fixtures](docs/registries.md). |
| APT | Run `make e2e` with `apt-get` and `gpgv`. Preserve the [signed fixture](tests/fixtures/apt/README.md) byte for byte. |
| Container or configuration | Run `docker compose config --quiet` and the [Compose quick start](README.md#quick-start) from your checkout. |
| Performance | Follow the [workload guide](docs/performance.md). Report latency, allocations, failures and upstream work on both revisions. |

Keep network-dependent checks [opt-in](docs/development/LIVE_APT.md).
Use temporary data directories and synthetic credentials. Keep signature
checks enabled. Follow the [engineering standards](docs/development/STANDARDS.md)
and [repository workflow](AGENTS.md). Record significant design decisions
with the [ADR template](docs/adr/TEMPLATE.md).

## Submit a pull request

1. Keep the diff focused. Include a regression test for a bug fix and document
   operator-visible changes. Run `git diff --check` and review staged files.
2. Use a descriptive Conventional Commit such as `fix(cache): release reservations after cancellation`
   or `docs: clarify the APT setup`. The [release workflow](docs/development/RELEASES.md)
   uses commit history to generate the changelog.
3. Push your branch to your fork with `git push -u origin HEAD` and open
   a pull request against **dev**. Include test results, skipped checks,
   compatibility risks and rollback steps where relevant.
4. Review the [CI results](https://github.com/a1383n/bandar/actions/workflows/ci.yml)
   and address review comments. Keep sensitive output out of public logs.

Contributions are covered by the project's [Apache License 2.0](LICENSE).
Check redistribution terms before adding dependencies, fixtures or assets.
